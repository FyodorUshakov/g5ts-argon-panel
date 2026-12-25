package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

type CharacterThemeDef struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Group        string `json:"group"` // "active", "sui_reserved", "minimal"
	PaletteName  string `json:"palette_name"`
	Primary      string `json:"primary"`
	DarkPrimary  string `json:"dark_primary"`
	DefaultFit   string `json:"default_fit"` // "contain", "cover", or "none"
	ExpectedWebp string `json:"expected_file"`
}

type CharacterThemeStatus struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Group        string `json:"group"`
	PaletteName  string `json:"palette_name"`
	Primary      string `json:"primary"`
	DarkPrimary  string `json:"dark_primary"`
	FitMode      string `json:"fit_mode"`
	HasImage     bool   `json:"has_image"`
	ImageURL     string `json:"image_url"`
	ExpectedFile string `json:"expected_file"`
	IsMinimal    bool   `json:"is_minimal"`
	IsReserved   bool   `json:"is_reserved"`
}

type ThemeStateFile struct {
	Version     int               `json:"version"`
	ActiveID    string            `json:"active_id"`
	ApplyAccent *bool             `json:"apply_accent,omitempty"`
	FitModes    map[string]string `json:"fit_modes,omitempty"`
}

type ThemePublicView struct {
	ActiveID    string                 `json:"active_id"`
	ApplyAccent bool                   `json:"apply_accent"`
	Active      CharacterThemeStatus   `json:"active"`
	Themes      []CharacterThemeStatus `json:"themes"`
	ThemesDir   string                 `json:"themes_dir"`
}

var reThemeAssetName = regexp.MustCompile(`^[a-z0-9_-]+\.(webp|png|jpg|jpeg)$`)

func BuiltinCharacterThemes() []CharacterThemeDef {
	return []CharacterThemeDef{
		// Active character themes
		{ID: "yu", Name: "余", Group: "active", PaletteName: "灶火朱红", Primary: "#b8292f", DarkPrimary: "#d9484e", DefaultFit: "contain", ExpectedWebp: "yu.webp"},
		{ID: "junwei", Name: "骏卫", Group: "active", PaletteName: "铁誓钢青", Primary: "#3f5e5c", DarkPrimary: "#628b88", DefaultFit: "cover", ExpectedWebp: "junwei.webp"},
		{ID: "minghe", Name: "明河", Group: "active", PaletteName: "奔霆琥珀金", Primary: "#a36e12", DarkPrimary: "#c48d24", DefaultFit: "cover", ExpectedWebp: "minghe.webp"},
		{ID: "si", Name: "祀", Group: "active", PaletteName: "青葱翠绿", Primary: "#367d4a", DarkPrimary: "#56a86d", DefaultFit: "cover", ExpectedWebp: "si.webp"},
		// Reserved Sui siblings slots (auto-promoted once <id>.webp is dropped into themesDir)
		{ID: "shuo", Name: "朔", Group: "sui_reserved", PaletteName: "丘山玄棕", Primary: "#7c5338", DarkPrimary: "#a87654", DefaultFit: "cover", ExpectedWebp: "shuo.webp"},
		{ID: "wang", Name: "望", Group: "sui_reserved", PaletteName: "阴阳玄墨", Primary: "#4f5560", DarkPrimary: "#858d9b", DefaultFit: "contain", ExpectedWebp: "wang.webp"},
		{ID: "ling", Name: "令", Group: "sui_reserved", PaletteName: "远山天青", Primary: "#3b7aa3", DarkPrimary: "#5fa0cc", DefaultFit: "contain", ExpectedWebp: "ling.webp"},
		{ID: "shu", Name: "黍", Group: "sui_reserved", PaletteName: "麦穗青金", Primary: "#7a8438", DarkPrimary: "#a3ae56", DefaultFit: "contain", ExpectedWebp: "shu.webp"},
		{ID: "nian", Name: "年", Group: "sui_reserved", PaletteName: "炽铁赤红", Primary: "#d13b2c", DarkPrimary: "#e35a4b", DefaultFit: "contain", ExpectedWebp: "nian.webp"},
		{ID: "xi", Name: "夕", Group: "sui_reserved", PaletteName: "水墨青绿", Primary: "#2f6f68", DarkPrimary: "#4b968d", DefaultFit: "contain", ExpectedWebp: "xi.webp"},
		// Pure solid Argon default (always placed last in the primary selector)
		{ID: "minimal", Name: "纯色极简", Group: "minimal", PaletteName: "无立绘", Primary: "#5e72e4", DarkPrimary: "#5a6cc5", DefaultFit: "none", ExpectedWebp: ""},
	}
}

type ThemeStore struct {
	statePath string
	themesDir string

	mu   sync.RWMutex
	data ThemeStateFile
}

func boolPtr(v bool) *bool { return &v }

func NewThemeStore(statePath, themesDir string) *ThemeStore {
	ts := &ThemeStore{
		statePath: statePath,
		themesDir: themesDir,
		data: ThemeStateFile{
			Version:     1,
			ActiveID:    "minimal",
			ApplyAccent: boolPtr(true),
			FitModes:    make(map[string]string),
		},
	}
	if themesDir != "" {
		_ = os.MkdirAll(themesDir, 0755)
	}
	ts.load()
	return ts
}

func findThemeDef(id string) (CharacterThemeDef, bool) {
	for _, d := range BuiltinCharacterThemes() {
		if d.ID == id {
			return d, true
		}
	}
	return CharacterThemeDef{}, false
}

func (ts *ThemeStore) load() {
	if ts.statePath == "" {
		return
	}
	b, err := os.ReadFile(ts.statePath)
	if err != nil {
		return
	}
	var st ThemeStateFile
	if err := json.Unmarshal(b, &st); err != nil {
		return
	}
	if _, ok := findThemeDef(st.ActiveID); !ok {
		st.ActiveID = "minimal"
	}
	if st.ApplyAccent == nil {
		st.ApplyAccent = boolPtr(true)
	}
	if st.FitModes == nil {
		st.FitModes = make(map[string]string)
	}
	ts.data = st
}

func (ts *ThemeStore) saveLocked() error {
	if ts.statePath == "" {
		return nil
	}
	if dir := filepath.Dir(ts.statePath); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0755)
	}
	b, err := json.MarshalIndent(ts.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := ts.statePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err == nil {
		if err := os.Rename(tmp, ts.statePath); err == nil {
			return nil
		}
		_ = os.Remove(tmp)
	}
	if err := os.WriteFile(ts.statePath, b, 0600); err != nil {
		if !strings.HasPrefix(ts.statePath, "/cache/") {
			return nil
		}
		return err
	}
	return nil
}

func (ts *ThemeStore) detectThemeImage(id string) (bool, string) {
	if id == "minimal" {
		return false, ""
	}
	if ts.themesDir != "" {
		for _, ext := range []string{".webp", ".jpg", ".jpeg", ".png"} {
			fname := id + ext
			full := filepath.Join(ts.themesDir, fname)
			if fi, err := os.Stat(full); err == nil && !fi.IsDir() && fi.Size() > 0 {
				return true, fmt.Sprintf("/themes/%s?v=%d", fname, fi.ModTime().Unix())
			}
		}
	}
	return false, ""
}

func (ts *ThemeStore) PublicView() ThemePublicView {
	ts.mu.RLock()
	activeID := ts.data.ActiveID
	applyAccent := true
	if ts.data.ApplyAccent != nil {
		applyAccent = *ts.data.ApplyAccent
	}
	fitMap := make(map[string]string, len(ts.data.FitModes))
	for k, v := range ts.data.FitModes {
		fitMap[k] = v
	}
	ts.mu.RUnlock()

	if _, ok := findThemeDef(activeID); !ok {
		activeID = "minimal"
	}

	defs := BuiltinCharacterThemes()
	statuses := make([]CharacterThemeStatus, 0, len(defs))
	var activeStatus CharacterThemeStatus
	for _, d := range defs {
		hasImg, imgURL := ts.detectThemeImage(d.ID)
		fit := d.DefaultFit
		if customFit, ok := fitMap[d.ID]; ok && (customFit == "contain" || customFit == "cover") && d.ID != "minimal" {
			fit = customFit
		}
		// Reserved Sui slots automatically graduate to primary row once an image file is present
		isReserved := d.Group == "sui_reserved" && !hasImg
		st := CharacterThemeStatus{
			ID:           d.ID,
			Name:         d.Name,
			Group:        d.Group,
			PaletteName:  d.PaletteName,
			Primary:      d.Primary,
			DarkPrimary:  d.DarkPrimary,
			FitMode:      fit,
			HasImage:     hasImg,
			ImageURL:     imgURL,
			ExpectedFile: d.ExpectedWebp,
			IsMinimal:    d.ID == "minimal",
			IsReserved:   isReserved,
		}
		if d.ID == activeID {
			activeStatus = st
		}
		statuses = append(statuses, st)
	}
	return ThemePublicView{
		ActiveID:    activeID,
		ApplyAccent: applyAccent,
		Active:      activeStatus,
		Themes:      statuses,
		ThemesDir:   ts.themesDir,
	}
}

func (ts *ThemeStore) Update(activeID, fitMode string, applyAccent *bool) (ThemePublicView, error) {
	ts.mu.Lock()
	if activeID != "" {
		if _, ok := findThemeDef(activeID); !ok {
			ts.mu.Unlock()
			return ThemePublicView{}, fmt.Errorf("不支持的主题标识: %s", activeID)
		}
		ts.data.ActiveID = activeID
	}
	if applyAccent != nil {
		v := *applyAccent
		ts.data.ApplyAccent = &v
	}
	if fitMode != "" {
		if fitMode != "contain" && fitMode != "cover" {
			ts.mu.Unlock()
			return ThemePublicView{}, fmt.Errorf("fit_mode 仅支持 contain 或 cover")
		}
		if ts.data.ActiveID != "minimal" {
			if ts.data.FitModes == nil {
				ts.data.FitModes = make(map[string]string)
			}
			ts.data.FitModes[ts.data.ActiveID] = fitMode
		}
	}
	err := ts.saveLocked()
	ts.mu.Unlock()
	if err != nil {
		return ThemePublicView{}, err
	}
	return ts.PublicView(), nil
}

func (ts *ThemeStore) ResolveAssetPath(relName string) (string, bool) {
	name := strings.ToLower(strings.TrimSpace(relName))
	if !reThemeAssetName.MatchString(name) || ts.themesDir == "" {
		return "", false
	}
	full := filepath.Join(ts.themesDir, name)
	fi, err := os.Stat(full)
	if err != nil || fi.IsDir() {
		return "", false
	}
	return full, true
}
