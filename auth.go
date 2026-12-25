package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookieName = "g5ts_sid"
	sessionTTL        = 24 * time.Hour
	failWindow        = 5 * time.Minute
	maxFailAttempts   = 10
	hashIterations    = 20000
)

var reAuthUser = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,32}$`)

type authStateFile struct {
	Version    int    `json:"version"`
	Username   string `json:"username"`
	SaltHex    string `json:"salt_hex"`
	PassHash   string `json:"pass_hash"`
	UpdatedAt  string `json:"updated_at"`
}

type AuthManager struct {
	statePath string

	mu       sync.Mutex
	username string
	salt     []byte
	passHash []byte
	sessions map[string]time.Time
	fails    map[string][]time.Time
}

func stretchPassword(salt []byte, password string) []byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(password))
	sum := h.Sum(nil)
	for i := 1; i < hashIterations; i++ {
		h.Reset()
		h.Write(sum)
		h.Write(salt)
		sum = h.Sum(sum[:0])
	}
	return sum
}

func NewAuthManager(statePath, initUser, initPass string) *AuthManager {
	if initUser == "" {
		initUser = "root"
	}
	if initPass == "" {
		initPass = "114514"
	}
	a := &AuthManager{
		statePath: statePath,
		sessions:  make(map[string]time.Time),
		fails:     make(map[string][]time.Time),
	}
	if a.loadFromDisk() {
		return a
	}
	_ = a.setCredentialsLocked(initUser, initPass)
	_ = a.saveLocked()
	return a
}

func (a *AuthManager) loadFromDisk() bool {
	if a.statePath == "" {
		return false
	}
	b, err := os.ReadFile(a.statePath)
	if err != nil {
		return false
	}
	var st authStateFile
	if err := json.Unmarshal(b, &st); err != nil {
		return false
	}
	salt, err1 := hex.DecodeString(st.SaltHex)
	ph, err2 := hex.DecodeString(st.PassHash)
	if err1 != nil || err2 != nil || len(salt) < 8 || len(ph) != sha256.Size || st.Username == "" {
		return false
	}
	a.username = st.Username
	a.salt = salt
	a.passHash = ph
	return true
}

func (a *AuthManager) setCredentialsLocked(username, password string) error {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	a.username = username
	a.salt = salt
	a.passHash = stretchPassword(salt, password)
	return nil
}

func (a *AuthManager) saveLocked() error {
	if a.statePath == "" {
		return nil
	}
	if dir := filepath.Dir(a.statePath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}
	st := authStateFile{
		Version:   1,
		Username:  a.username,
		SaltHex:   hex.EncodeToString(a.salt),
		PassHash:  hex.EncodeToString(a.passHash),
		UpdatedAt: time.Now().Format("2006-01-02 15:04:05"),
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.statePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err == nil {
		if err := os.Rename(tmp, a.statePath); err == nil {
			return nil
		}
		_ = os.Remove(tmp)
	}
	if err := os.WriteFile(a.statePath, b, 0600); err != nil {
		if !strings.HasPrefix(a.statePath, "/cache/") {
			return nil
		}
		return err
	}
	return nil
}

func (a *AuthManager) Username() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.username
}

func (a *AuthManager) Verify(username, password string) bool {
	a.mu.Lock()
	uExpected := a.username
	salt := append([]byte(nil), a.salt...)
	pExpected := append([]byte(nil), a.passHash...)
	a.mu.Unlock()

	uh1 := sha256.Sum256([]byte(username))
	uh2 := sha256.Sum256([]byte(uExpected))
	uOK := subtle.ConstantTimeCompare(uh1[:], uh2[:]) == 1
	ph := stretchPassword(salt, password)
	pOK := subtle.ConstantTimeCompare(ph, pExpected) == 1
	return uOK && pOK
}

func (a *AuthManager) ChangePassword(currentPass, newUser, newPass string, keepSessionToken string) error {
	newUser = strings.TrimSpace(newUser)
	if newUser == "" {
		newUser = a.Username()
	}
	if !reAuthUser.MatchString(newUser) {
		return fmt.Errorf("用户名仅支持 1-32 位字母、数字、点、下划线或短横线")
	}
	if len(newPass) < 4 || len(newPass) > 64 {
		return fmt.Errorf("新密码长度需在 4 到 64 个字符之间")
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	phCur := stretchPassword(a.salt, currentPass)
	if subtle.ConstantTimeCompare(phCur, a.passHash) != 1 {
		return fmt.Errorf("当前密码不正确")
	}
	if err := a.setCredentialsLocked(newUser, newPass); err != nil {
		return err
	}
	if err := a.saveLocked(); err != nil {
		return fmt.Errorf("保存密码配置失败: %v", err)
	}
	// Invalidate all other sessions except the current active browser session
	for tok := range a.sessions {
		if tok != keepSessionToken {
			delete(a.sessions, tok)
		}
	}
	return nil
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *AuthManager) AllowAttempt(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	cutoff := time.Now().Add(-failWindow)
	list := a.fails[ip]
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(a.fails, ip)
		return true
	}
	a.fails[ip] = kept
	return len(kept) < maxFailAttempts
}

func (a *AuthManager) RecordFail(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fails[ip] = append(a.fails[ip], time.Now())
}

func (a *AuthManager) ClearFail(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.fails, ip)
}

func (a *AuthManager) CreateSession(w http.ResponseWriter) error {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return err
	}
	token := hex.EncodeToString(raw[:])
	now := time.Now()

	a.mu.Lock()
	for k, exp := range a.sessions {
		if now.After(exp) {
			delete(a.sessions, k)
		}
	}
	a.sessions[token] = now.Add(sessionTTL)
	a.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
	return nil
}

func (a *AuthManager) CurrentSessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func (a *AuthManager) IsAuthenticated(r *http.Request) bool {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return false
	}
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[c.Value]
	if !ok {
		return false
	}
	if now.After(exp) {
		delete(a.sessions, c.Value)
		return false
	}
	return true
}

func (a *AuthManager) DestroySession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}
