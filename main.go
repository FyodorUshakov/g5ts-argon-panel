package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
)

//go:embed web/*
var webFS embed.FS

type ActionRequest struct {
	Action    string            `json:"action"`
	Params    map[string]string `json:"params"`
	Confirmed bool              `json:"confirmed"`
}

type ActionResponse struct {
	OK             bool   `json:"ok"`
	DryRun         bool   `json:"dry_run"`
	ReadOnlyLocked bool   `json:"readonly_locked"`
	Action         string `json:"action"`
	Summary        string `json:"summary"`
	Command        string `json:"command"`
	Output         string `json:"output,omitempty"`
	Message        string `json:"message"`
}

var (
	reBandList = regexp.MustCompile(`^[0-9,]+$`)
	reDigits   = regexp.MustCompile(`^[0-9]+$`)
	reIP       = regexp.MustCompile(`^[0-9a-fA-F.:]+$`)
	rePhone    = regexp.MustCompile(`^\+?[0-9]{3,20}$`)
)

func buildActionPlan(req ActionRequest) (summary string, cmd string, err error) {
	p := req.Params
	switch req.Action {
	case "net_select":
		allowed := map[string]string{
			"Only_5G":        "仅 5G SA",
			"5G_NSA":         "仅 5G NSA",
			"WL_AND_5G":      "5G / 4G / 3G 自动",
			"Only_LTE":       "仅 4G LTE",
			"Only_4G_AND_3G": "仅 4G / 3G",
		}
		v := p["net_select"]
		label, ok := allowed[v]
		if !ok {
			return "", "", fmt.Errorf("不支持的选网模式: %s", v)
		}
		return "切换网络制式为 " + label,
			fmt.Sprintf(`ubus call zte_nwinfo_api nwinfo_set_netselect '{"net_select":"%s"}'`, v), nil

	case "sa_band_lock":
		bands := strings.TrimSpace(p["bands"])
		if bands == "" || !reBandList.MatchString(bands) {
			return "", "", fmt.Errorf("频段列表格式错误（应为逗号分隔数字，如 78 或 1,28,41,78）")
		}
		return "设置 5G SA 锁频为 n" + strings.ReplaceAll(bands, ",", ", n"),
			fmt.Sprintf(`ubus call zte_nwinfo_api nwinfo_set_sa_bandlock '{"nr5g_sa_band_lock":"%s"}'`, bands), nil

	case "nr_cell_lock":
		pci := strings.TrimSpace(p["pci"])
		arfcn := strings.TrimSpace(p["arfcn"])
		band := strings.TrimSpace(strings.TrimPrefix(p["band"], "n"))
		if !reDigits.MatchString(pci) || !reDigits.MatchString(arfcn) || !reDigits.MatchString(band) {
			return "", "", fmt.Errorf("PCI、ARFCN 与 Band 必须为纯数字")
		}
		return fmt.Sprintf("锁定 5G 小区（Band n%s / PCI %s / ARFCN %s）", band, pci, arfcn),
			fmt.Sprintf(`ubus call zte_nwinfo_api nwinfo_lock_nr_cell '{"lock_nr_pci":"%s","lock_nr_earfcn":"%s","lock_nr_cell_band":"%s"}'`, pci, arfcn, band), nil

	case "reset_band_cell":
		return "重置全部锁频与锁小区设置，恢复默认自动选网",
			`ubus call zte_nwinfo_api nwinfo_reset_band_cell_setting '{}'`, nil

	case "antenna_mode":
		v := p["state"]
		if v != "internal" && v != "external" {
			return "", "", fmt.Errorf("天线模式仅支持 internal 或 external")
		}
		label := "内置天线"
		if v == "external" {
			label = "外置天线"
		}
		return "切换天线模式为 " + label,
			fmt.Sprintf(`ubus call zte_nwinfo_api nwinfo_set_external_ant '{"ant_ext_inter_state":"%s"}'`, v), nil

	case "sim_slot":
		slot := p["slot"]
		if slot != "1" && slot != "2" {
			return "", "", fmt.Errorf("SIM 卡槽仅支持 1（插拔卡）或 2（内置卡）")
		}
		return "切换当前 SIM 卡槽至卡槽 " + slot,
			fmt.Sprintf(`ubus call zwrt_zte_mdm.api sim_switch_slot '{"slot":%s}'`, slot), nil

	case "wan_dns":
		mode := p["mode"]
		if mode != "auto" && mode != "manual" {
			return "", "", fmt.Errorf("DNS 模式仅支持 auto 或 manual")
		}
		dns1 := strings.TrimSpace(p["dns1"])
		dns2 := strings.TrimSpace(p["dns2"])
		if mode == "manual" && (!reIP.MatchString(dns1) || (dns2 != "" && !reIP.MatchString(dns2))) {
			return "", "", fmt.Errorf("手动 DNS 地址格式无效")
		}
		return fmt.Sprintf("修改 WAN DNS 模式为 %s（%s / %s）", mode, dns1, dns2),
			fmt.Sprintf(`ubus call zwrt_router.api router_set_wan_dns '{"dns_mode":"%s","prefer_dns_manual":"%s","standby_dns_manual":"%s"}'`, mode, dns1, dns2), nil

	case "upnp_toggle":
		en := p["enable"]
		if en != "0" && en != "1" {
			return "", "", fmt.Errorf("UPnP 开关值无效")
		}
		return "切换 UPnP 为 " + map[string]string{"1": "开启", "0": "关闭"}[en],
			fmt.Sprintf(`ubus call zwrt_router.api router_set_upnp_switch '{"enable_upnp":%s}'`, en), nil

	case "dmz_config":
		en := p["enable"]
		ip := strings.TrimSpace(p["ip"])
		if en != "0" && en != "1" {
			return "", "", fmt.Errorf("DMZ 开关值无效")
		}
		if en == "1" && !reIP.MatchString(ip) {
			return "", "", fmt.Errorf("DMZ 目标 IP 格式无效")
		}
		return fmt.Sprintf("更新 DMZ 设置（开关=%s，IP=%s）", en, ip),
			fmt.Sprintf(`ubus call zwrt_router.api router_set_dmz '{"dmz_enable":%s,"dmz_ip":"%s"}'`, en, ip), nil

	case "sms_delete":
		id := strings.TrimSpace(p["id"])
		if !reDigits.MatchString(id) {
			return "", "", fmt.Errorf("短信 ID 必须为数字")
		}
		return "删除短信 #" + id,
			fmt.Sprintf(`ubus call zwrt_wms zwrt_wms_delete_sms '{"id":"%s"}'`, id), nil

	case "sms_batch_delete":
		ids := strings.TrimSpace(p["ids"])
		if ids == "" || !reBandList.MatchString(ids) {
			return "", "", fmt.Errorf("请先勾选要删除的短信")
		}
		rawParts := strings.Split(ids, ",")
		parts := make([]string, 0, len(rawParts))
		seen := make(map[string]bool, len(rawParts))
		for _, item := range rawParts {
			item = strings.TrimSpace(item)
			if item == "" || !reDigits.MatchString(item) || seen[item] {
				continue
			}
			seen[item] = true
			parts = append(parts, item)
		}
		if len(parts) == 0 {
			return "", "", fmt.Errorf("未找到有效的短信 ID")
		}
		return fmt.Sprintf("批量删除所选的 %d 条短信", len(parts)),
			fmt.Sprintf(`for id in %s; do ubus call zwrt_wms zwrt_wms_delete_sms "{\"id\":\"$id\"}"; done`, strings.Join(parts, " ")), nil

	case "sms_mark_read":
		id := strings.TrimSpace(p["id"])
		if !reDigits.MatchString(id) {
			return "", "", fmt.Errorf("短信 ID 必须为数字")
		}
		return "将短信 #" + id + " 标记为已读",
			fmt.Sprintf(`ubus call zwrt_wms zwrt_wms_modify_tag '{"id":"%s","tag":0}'`, id), nil

	case "sms_mark_unread":
		id := strings.TrimSpace(p["id"])
		if !reDigits.MatchString(id) {
			return "", "", fmt.Errorf("短信 ID 必须为数字")
		}
		return "将短信 #" + id + " 标记为未读",
			fmt.Sprintf(`ubus call zwrt_wms zwrt_wms_modify_tag '{"id":"%s","tag":1}'`, id), nil

	case "sms_mark_all_read":
		ids := strings.TrimSpace(p["ids"])
		if ids == "" || !reBandList.MatchString(ids) {
			return "", "", fmt.Errorf("没有可标记的未读短信")
		}
		parts := strings.Split(ids, ",")
		return fmt.Sprintf("将当前 %d 条未读短信全部标记为已读", len(parts)),
			fmt.Sprintf(`for id in %s; do ubus call zwrt_wms zwrt_wms_modify_tag "{\"id\":\"$id\",\"tag\":0}"; done`, strings.Join(parts, " ")), nil

	case "sms_send":
		num := strings.TrimSpace(p["number"])
		body := strings.TrimSpace(p["body"])
		if !rePhone.MatchString(num) || body == "" {
			return "", "", fmt.Errorf("请输入有效的收件人号码和短信内容")
		}
		cmd, _, _ := buildZTESendSMSCommand(num, body, time.Now())
		return fmt.Sprintf("向 %s 发送短信（%d 字）", num, len([]rune(body))), cmd, nil

	case "reboot":
		return "重启中兴 G5TS 路由器（将中断网络约 60 秒）",
			`ubus call zwrt_mc.device.manager device_reboot '{"moduleName":"WEB"}'`, nil

	default:
		return "", "", fmt.Errorf("未知操作: %s", req.Action)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	if os.Getenv("G5TS_ASKPASS_MODE") == "1" {
		fmt.Println(os.Getenv("G5TS_SSH_PASS"))
		return
	}

	cfg := Config{}
	flag.StringVar(&cfg.ListenAddr, "addr", "127.0.0.1:8090", "HTTP listen address")
	flag.StringVar(&cfg.Mode, "mode", "ssh", "data source mode: ssh or local")
	flag.StringVar(&cfg.SSHHost, "ssh-host", "192.168.0.1", "CPE SSH host")
	flag.StringVar(&cfg.SSHPort, "ssh-port", "22", "CPE SSH port")
	flag.StringVar(&cfg.SSHUser, "ssh-user", "root", "CPE SSH user")
	allowWrite := flag.Bool("allow-write", false, "unlock real write execution (default false = strict read-only preview)")
	pollSec := flag.Int("poll", 5, "telemetry polling interval in seconds")
	memLimitMB := flag.Int("mem-limit", 0, "soft Go memory limit in MiB (0 = auto: 12 MiB in local mode)")
	defaultUser := os.Getenv("G5TS_AUTH_USER")
	if defaultUser == "" {
		defaultUser = "root"
	}
	defaultPass := os.Getenv("G5TS_AUTH_PASS")
	if defaultPass == "" {
		defaultPass = "114514"
	}
	authUser := flag.String("auth-user", defaultUser, "initial panel login username (used only if auth-file does not exist)")
	authPass := flag.String("auth-pass", defaultPass, "initial panel login password (used only if auth-file does not exist)")
	authFile := flag.String("auth-file", "", "auth credentials hash JSON path (default: ./auth_state.json or /cache/g5ts_auth.json)")
	trafficFile := flag.String("traffic-file", "", "traffic calibration state JSON path (default: ./traffic_state.json or /cache/g5ts_traffic.json)")
	themeFile := flag.String("theme-file", "", "character theme state JSON path (default: ./theme_state.json or /cache/g5ts_theme.json)")
	themesDir := flag.String("themes-dir", "", "external directory for lazy-loaded character .webp assets (default: ./themes or /cache/g5ts_themes)")
	ttydURL := flag.String("ttyd-url", "http://192.168.0.1:7305", "upstream ttyd HTTP base URL for /terminal/ proxy")
	ttydAuth := flag.String("ttyd-auth", os.Getenv("G5TS_TTYD_AUTH"), "optional upstream ttyd Basic auth 'user:pass' (auto-detected from /etc/init.d/ttyd in local mode)")
	flag.Parse()

	statePath := *trafficFile
	if statePath == "" {
		if cfg.Mode == "local" {
			statePath = "/cache/g5ts_traffic.json"
		} else {
			statePath = "traffic_state.json"
		}
	}
	authPath := *authFile
	if authPath == "" {
		if cfg.Mode == "local" {
			authPath = "/cache/g5ts_auth.json"
		} else {
			authPath = "auth_state.json"
		}
	}
	themePath := *themeFile
	if themePath == "" {
		if cfg.Mode == "local" {
			themePath = "/cache/g5ts_theme.json"
		} else {
			themePath = "theme_state.json"
		}
	}
	resolvedThemesDir := *themesDir
	if resolvedThemesDir == "" {
		if cfg.Mode == "local" {
			resolvedThemesDir = "/cache/g5ts_themes"
		} else {
			resolvedThemesDir = "themes"
		}
	}
	trafficStore := NewTrafficStore(statePath)
	themeStore := NewThemeStore(themePath, resolvedThemesDir)

	auth := NewAuthManager(authPath, *authUser, *authPass)
	resolvedTtydAuth := strings.TrimSpace(*ttydAuth)
	if resolvedTtydAuth == "" && cfg.Mode == "local" {
		resolvedTtydAuth = detectLocalTtydAuth("/etc/init.d/ttyd")
	}

	limitMB := *memLimitMB
	if limitMB == 0 && cfg.Mode == "local" {
		limitMB = 12
	}
	if limitMB > 0 {
		debug.SetGCPercent(40)
		debug.SetMemoryLimit(int64(limitMB) << 20)
	}

	cfg.ReadOnly = !*allowWrite
	cfg.PollEvery = time.Duration(*pollSec) * time.Second
	cfg.SSHPass = os.Getenv("CPE_PASS")

	collector, err := NewCollector(cfg)
	if err != nil {
		log.Fatalf("collector init failed: %v", err)
	}
	defer collector.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	log.Printf("Starting ZTE G5TS Panel on http://%s (mode=%s, read_only=%v, poll=%v, auth_user=%s)",
		cfg.ListenAddr, cfg.Mode, cfg.ReadOnly, cfg.PollEvery, auth.Username())
	collector.Start(ctx)

	mux := http.NewServeMux()

	requireAPIAuth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !auth.IsAuthenticated(r) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "未登录或会话已过期"})
				return
			}
			next(w, r)
		}
	}

	mux.HandleFunc("/api/login", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		ip := clientIP(r)
		if !auth.AllowAttempt(ip) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "尝试次数过多，请 5 分钟后再试。"})
			return
		}
		var username, password string
		ct := r.Header.Get("Content-Type")
		if strings.Contains(ct, "application/json") {
			var body struct {
				Username string `json:"username"`
				Password string `json:"password"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
				return
			}
			username = strings.TrimSpace(body.Username)
			password = body.Password
		} else {
			_ = r.ParseForm()
			username = strings.TrimSpace(r.FormValue("luci_username"))
			password = r.FormValue("luci_password")
		}
		if !auth.Verify(username, password) {
			auth.RecordFail(ip)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "用户名或密码错误，请重试。"})
			return
		}
		auth.ClearFail(ip)
		if err := auth.CreateSession(w); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "创建会话失败"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		auth.DestroySession(w, r)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/auth/info", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"username":  auth.Username(),
			"auth_file": authPath,
		})
	}))

	// Public lightweight theme config endpoint (safe pre-login read; writes require auth)
	mux.HandleFunc("/api/theme", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, themeStore.PublicView())
		case http.MethodPost:
			if !auth.IsAuthenticated(r) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "未登录或会话已过期"})
				return
			}
			var req struct {
				ActiveID    string `json:"active_id"`
				FitMode     string `json:"fit_mode"`
				ApplyAccent *bool  `json:"apply_accent"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "参数格式无效"})
				return
			}
			view, err := themeStore.Update(strings.TrimSpace(req.ActiveID), strings.TrimSpace(req.FitMode), req.ApplyAccent)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "theme": view})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "GET or POST required"})
		}
	})

	// External lazy-loaded theme assets (/themes/<id>.webp) — never embedded into binary
	mux.HandleFunc("/themes/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/themes/")
		if full, ok := themeStore.ResolveAssetPath(name); ok {
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.ServeFile(w, r, full)
			return
		}
		http.NotFound(w, r)
	})

	mux.HandleFunc("/api/auth/password", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req struct {
			CurrentPassword string `json:"current_password"`
			NewUsername     string `json:"new_username"`
			NewPassword     string `json:"new_password"`
			ConfirmPassword string `json:"confirm_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请求格式无效"})
			return
		}
		if req.NewPassword != req.ConfirmPassword {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "两次输入的新密码不一致"})
			return
		}
		if err := auth.ChangePassword(req.CurrentPassword, req.NewUsername, req.NewPassword, auth.CurrentSessionToken(r)); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"username": auth.Username(),
			"message":  "面板登录凭据已更新并持久化保存。",
		})
	}))

	// Same-origin authenticated reverse proxy to ttyd (supports HTTP + WebSocket seamlessly)
	if parsedTtyd, err := url.Parse(*ttydURL); err == nil && parsedTtyd.Host != "" {
		ttydProxy := httputil.NewSingleHostReverseProxy(parsedTtyd)
		origDirector := ttydProxy.Director
		basicHeader := ""
		if resolvedTtydAuth != "" {
			basicHeader = "Basic " + base64.StdEncoding.EncodeToString([]byte(resolvedTtydAuth))
		}
		ttydProxy.Director = func(req *http.Request) {
			origDirector(req)
			req.Host = parsedTtyd.Host
			if basicHeader != "" {
				req.Header.Set("Authorization", basicHeader)
			}
			// Match upstream origin so ttyd WebSocket check always accepts same-origin proxied connections
			if req.Header.Get("Origin") != "" {
				req.Header.Set("Origin", parsedTtyd.Scheme+"://"+parsedTtyd.Host)
			}
		}
		ttydProxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><body style='font-family:sans-serif;background:#1e1e1e;color:#e6e6e6;padding:24px'><h3>无法连接 Web 终端 (ttyd)</h3><p style='opacity:.8'>请确认路由器上的 ttyd 服务（%s）正在运行：%s</p></body>", parsedTtyd.Host, err.Error())
		}

		mux.HandleFunc("/terminal", func(w http.ResponseWriter, r *http.Request) {
			if !auth.IsAuthenticated(r) {
				http.Redirect(w, r, "/login#terminal", http.StatusFound)
				return
			}
			http.Redirect(w, r, "/terminal/", http.StatusMovedPermanently)
		})
		mux.HandleFunc("/terminal/", func(w http.ResponseWriter, r *http.Request) {
			if !auth.IsAuthenticated(r) {
				if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
					http.Error(w, "unauthorized", http.StatusUnauthorized)
					return
				}
				http.Redirect(w, r, "/login#terminal", http.StatusFound)
				return
			}
			r2 := r.Clone(r.Context())
			r2.URL.Path = strings.TrimPrefix(r.URL.Path, "/terminal")
			if r2.URL.Path == "" {
				r2.URL.Path = "/"
			}
			r2.URL.RawPath = ""
			ttydProxy.ServeHTTP(w, r2)
		})
	}

	mux.HandleFunc("/api/snapshot", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		collector.Touch()
		if r.URL.Query().Get("refresh") == "1" {
			pctx, pc := context.WithTimeout(r.Context(), 8*time.Second)
			defer pc()
			writeJSON(w, http.StatusOK, collector.PollOnce(pctx))
			return
		}
		writeJSON(w, http.StatusOK, collector.Latest())
	}))

	mux.HandleFunc("/api/sms", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("refresh") == "1"
		pctx, pc := context.WithTimeout(r.Context(), 20*time.Second)
		defer pc()
		msgs, err := collector.FetchSMS(pctx, force)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
	}))

	mux.HandleFunc("/api/traffic", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		snap := collector.Latest()
		writeJSON(w, http.StatusOK, map[string]any{
			"traffic":   trafficStore.ComputeView(snap, time.Now()),
			"read_only": cfg.ReadOnly,
		})
	}))

	mux.HandleFunc("/api/traffic/settings", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req struct {
			QueryNumber  string  `json:"query_number"`
			QueryCmd     string  `json:"query_cmd"`
			BillingDay   int     `json:"billing_day"`
			PlanTotalGB  float64 `json:"plan_total_gb"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数格式错误"})
			return
		}
		num := strings.TrimSpace(req.QueryNumber)
		cmd := strings.TrimSpace(req.QueryCmd)
		if num != "" && !rePhone.MatchString(num) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "运营商查询号码格式无效"})
			return
		}
		if len([]rune(cmd)) > 32 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "查询指令过长"})
			return
		}
		planBytes := int64(0)
		if req.PlanTotalGB > 0 {
			planBytes = int64(req.PlanTotalGB * unitGB)
		}
		snap := collector.Latest()
		if err := trafficStore.UpdateSettings(snap, num, cmd, req.BillingDay, planBytes); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存配置失败: " + err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"traffic": trafficStore.ComputeView(snap, time.Now()),
		})
	}))

	mux.HandleFunc("/api/traffic/manual", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req struct {
			TotalGB  float64 `json:"total_gb"`
			UsedGB   float64 `json:"used_gb"`
			RemainGB float64 `json:"remain_gb"`
			HasUsed  bool    `json:"has_used"`
			HasRem   bool    `json:"has_remain"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数格式错误"})
			return
		}
		if !req.HasUsed && !req.HasRem {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请至少填写官方已用流量或剩余流量"})
			return
		}
		pctx, pc := context.WithTimeout(r.Context(), 8*time.Second)
		defer pc()
		snap := collector.PollOnce(pctx)
		counterNow := snap.Traffic.TotalRxB + snap.Traffic.TotalTxB

		totalB := int64(-1)
		usedB := int64(-1)
		remB := int64(-1)
		if req.TotalGB > 0 {
			totalB = int64(req.TotalGB * unitGB)
		}
		if req.HasUsed && req.UsedGB >= 0 {
			usedB = int64(req.UsedGB * unitGB)
		}
		if req.HasRem && req.RemainGB >= 0 {
			remB = int64(req.RemainGB * unitGB)
		}
		if totalB < 0 && usedB >= 0 && remB >= 0 {
			totalB = usedB + remB
		}
		if usedB < 0 && totalB >= 0 && remB >= 0 {
			if totalB >= remB {
				usedB = totalB - remB
			} else {
				usedB = 0
			}
		}
		if remB < 0 && totalB >= 0 && usedB >= 0 {
			if totalB >= usedB {
				remB = totalB - usedB
			} else {
				remB = 0
			}
		}

		anchor := TrafficAnchor{
			Source:              "manual",
			OfficialTotalBytes:  totalB,
			OfficialUsedBytes:   usedB,
			OfficialRemainBytes: remB,
			CounterAtCalib:      counterNow,
		}
		if err := trafficStore.SetAnchor(snap, anchor, time.Now()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存锚点失败: " + err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"traffic": trafficStore.ComputeView(snap, time.Now()),
		})
	}))

	mux.HandleFunc("/api/traffic/clear", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		snap := collector.Latest()
		if err := trafficStore.ClearAnchor(snap); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "清除失败: " + err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"traffic": trafficStore.ComputeView(snap, time.Now()),
		})
	}))

	mux.HandleFunc("/api/traffic/scan-sms", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("refresh") == "1"
		pctx, pc := context.WithTimeout(r.Context(), 20*time.Second)
		defer pc()
		msgs, err := collector.FetchSMS(pctx, force)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
			return
		}
		records := ScanTrafficSMS(msgs)
		writeJSON(w, http.StatusOK, map[string]any{
			"records": records,
			"total":   len(records),
		})
	}))

	mux.HandleFunc("/api/traffic/parse-test", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req struct {
			Number  string `json:"number"`
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数格式错误"})
			return
		}
		parsed, ok := ParseCarrierTrafficSMS(SMSMessage{
			ID:      0,
			Number:  strings.TrimSpace(req.Number),
			Date:    time.Now().Format("2006-01-02 15:04:05"),
			Content: req.Content,
		})
		writeJSON(w, http.StatusOK, map[string]any{
			"matched": ok,
			"parsed":  parsed,
		})
	}))

	mux.HandleFunc("/api/traffic/apply-sms", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req struct {
			SMSID   int    `json:"sms_id"`
			RawText string `json:"raw_text"`
			Number  string `json:"number"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数格式错误"})
			return
		}
		var target ParsedTrafficSMS
		var found bool
		if strings.TrimSpace(req.RawText) != "" {
			target, found = ParseCarrierTrafficSMS(SMSMessage{
				ID:      req.SMSID,
				Number:  strings.TrimSpace(req.Number),
				Content: req.RawText,
			})
		} else {
			pctx, pc := context.WithTimeout(r.Context(), 20*time.Second)
			defer pc()
			msgs, err := collector.FetchSMS(pctx, false)
			if err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
				return
			}
			for _, rec := range ScanTrafficSMS(msgs) {
				if req.SMSID > 0 && rec.SMSID == req.SMSID {
					target = rec
					found = true
					break
				}
				if req.SMSID == 0 && rec.Category == "general" {
					target = rec
					found = true
					break
				}
			}
		}
		if !found {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未找到可解析的通用流量短信"})
			return
		}
		pctx, pc := context.WithTimeout(r.Context(), 8*time.Second)
		defer pc()
		snap := collector.PollOnce(pctx)
		counterNow := snap.Traffic.TotalRxB + snap.Traffic.TotalTxB

		anchor := TrafficAnchor{
			Source:              "sms",
			SMSID:               target.SMSID,
			SMSNumber:           target.Number,
			SMSCutoffTime:       target.CutoffTime,
			SMSExcerpt:          target.Excerpt,
			OfficialTotalBytes:  target.TotalBytes,
			OfficialUsedBytes:   target.UsedBytes,
			OfficialRemainBytes: target.RemainBytes,
			OfficialOverageB:    target.OverageBytes,
			DirTotalBytes:       target.DirTotalBytes,
			DirUsedBytes:        target.DirUsedBytes,
			DirRemainBytes:      target.DirRemainBytes,
			CounterAtCalib:      counterNow,
		}
		if err := trafficStore.SetAnchor(snap, anchor, time.Now()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存锚点失败: " + err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"parsed":  target,
			"traffic": trafficStore.ComputeView(snap, time.Now()),
		})
	}))

	mux.HandleFunc("/api/traffic/calibrate-sms", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req struct {
			Number    string `json:"number"`
			Command   string `json:"command"`
			Confirmed bool   `json:"confirmed"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "参数格式错误"})
			return
		}
		snap := collector.Latest()
		view := trafficStore.ComputeView(snap, time.Now())
		num := strings.TrimSpace(req.Number)
		if num == "" {
			num = view.QueryNumber
		}
		cmdText := strings.TrimSpace(req.Command)
		if cmdText == "" {
			cmdText = view.QueryCmd
		}
		if !rePhone.MatchString(num) || cmdText == "" || len([]rune(cmdText)) > 32 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "查询号码或查询指令无效"})
			return
		}

		ubusCmd, encType, hexBody := buildZTESendSMSCommand(num, cmdText, time.Now())
		summary := fmt.Sprintf("向 %s 发送流量查询指令「%s」，等待运营商回复后自动对齐本机计数器", num, cmdText)

		if cfg.ReadOnly {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":              true,
				"dry_run":         true,
				"readonly_locked": true,
				"summary":         summary,
				"command":         ubusCmd,
				"encode_type":     encType,
				"hex_body":        hexBody,
				"message":         "当前为本地只读模式，未真实发送运营商短信。放开写入后将自动发送并轮询等待运营商回复完成校准。",
			})
			return
		}
		if !req.Confirmed {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":              true,
				"dry_run":         true,
				"readonly_locked": false,
				"summary":         summary,
				"command":         ubusCmd,
				"encode_type":     encType,
				"hex_body":        hexBody,
				"message":         "请确认后发送免费查询短信（发送后将自动等待运营商回复最多 45 秒）。",
			})
			return
		}

		// Record current max SMS ID before sending
		preCtx, preCancel := context.WithTimeout(r.Context(), 10*time.Second)
		preMsgs, _ := collector.FetchSMS(preCtx, true)
		preCancel()
		beforeMaxID := 0
		for _, m := range preMsgs {
			if m.ID > beforeMaxID {
				beforeMaxID = m.ID
			}
		}

		// Send query SMS via ZTE native ubus
		sendCtx, sendCancel := context.WithTimeout(r.Context(), 12*time.Second)
		out, err := collector.runCommand(sendCtx, ubusCmd)
		sendCancel()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"ok":      false,
				"message": "发送查询短信失败: " + err.Error(),
			})
			return
		}

		// Poll inbox every 3s for up to 48s waiting for carrier reply.
		// IMPORTANT: Multi-segment SMS (like China Telecom 108) arrives segment-by-segment
		// over 3-6s, so once a matching message appears we wait until its content stabilizes
		// across 2 consecutive polls before parsing!
		deadline := time.Now().Add(48 * time.Second)
		var matched *ParsedTrafficSMS
		var candID int
		var candContent string
		stableCount := 0
		for time.Now().Before(deadline) {
			select {
			case <-r.Context().Done():
				writeJSON(w, http.StatusRequestTimeout, map[string]any{"ok": false, "message": "等待已取消"})
				return
			case <-time.After(3 * time.Second):
			}
			qCtx, qCancel := context.WithTimeout(r.Context(), 8*time.Second)
			msgs, err := collector.FetchSMS(qCtx, true)
			qCancel()
			if err != nil {
				continue
			}
			var latestRaw *SMSMessage
			for i := range msgs {
				m := &msgs[i]
				if m.ID <= beforeMaxID || m.Tag == "2" {
					continue
				}
				if strings.HasSuffix(m.Number, num) || strings.HasPrefix(m.Number, num) || m.Number == num {
					if latestRaw == nil || m.ID > latestRaw.ID {
						latestRaw = m
					}
				}
			}
			if latestRaw == nil {
				continue
			}
			if latestRaw.ID == candID && latestRaw.Content == candContent {
				stableCount++
			} else {
				candID = latestRaw.ID
				candContent = latestRaw.Content
				stableCount = 0
				continue
			}
			if stableCount >= 1 {
				if parsed, ok := ParseCarrierTrafficSMS(*latestRaw); ok && parsed.Category == "general" {
					cp := parsed
					matched = &cp
					break
				}
			}
		}

		if matched == nil && candID > 0 {
			// Fallback parse if deadline arrived right after content changed
			if parsed, ok := ParseCarrierTrafficSMS(SMSMessage{ID: candID, Number: num, Date: time.Now().Format("2006-01-02 15:04:05"), Content: candContent}); ok && parsed.Category == "general" {
				cp := parsed
				matched = &cp
			}
		}

		if matched == nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":      true,
				"sent":    true,
				"matched": false,
				"output":  strings.TrimSpace(out),
				"message": "查询短信已发送，48 秒内暂未收到可解析的通用流量回复。稍后收到短信时点击「从收件箱识别」即可一键对齐。",
			})
			return
		}

		// Anchor to live counter at the moment the reply arrives (zero double counting)
		snapCtx, snapCancel := context.WithTimeout(r.Context(), 8*time.Second)
		freshSnap := collector.PollOnce(snapCtx)
		snapCancel()
		counterNow := freshSnap.Traffic.TotalRxB + freshSnap.Traffic.TotalTxB

		anchor := TrafficAnchor{
			Source:              "sms",
			SMSID:               matched.SMSID,
			SMSNumber:           matched.Number,
			SMSCutoffTime:       matched.CutoffTime,
			SMSExcerpt:          matched.Excerpt,
			OfficialTotalBytes:  matched.TotalBytes,
			OfficialUsedBytes:   matched.UsedBytes,
			OfficialRemainBytes: matched.RemainBytes,
			OfficialOverageB:    matched.OverageBytes,
			DirTotalBytes:       matched.DirTotalBytes,
			DirUsedBytes:        matched.DirUsedBytes,
			DirRemainBytes:      matched.DirRemainBytes,
			CounterAtCalib:      counterNow,
		}
		if err := trafficStore.SetAnchor(freshSnap, anchor, time.Now()); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "message": "校准结果保存失败: " + err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"sent":    true,
			"matched": true,
			"parsed":  matched,
			"traffic": trafficStore.ComputeView(freshSnap, time.Now()),
			"message": "已收到运营商官方回复并完成对齐校准。",
		})
	}))

	mux.HandleFunc("/api/cellular/scan-neighbors", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req struct {
			Confirmed bool `json:"confirmed"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		ubusCmd := `ubus call zte_nwinfo_api nwinfo_scan_nbr '{}'`
		summary := "执行 5G 深度全频扫描：基带将暂时断开当前 5G 上网连接约 30 至 90 秒以搜索周边全部 5G 小区及信号强度（RSRP），扫描完成后自动重连恢复上网。"

		if cfg.ReadOnly {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":              true,
				"dry_run":         true,
				"readonly_locked": true,
				"summary":         summary,
				"command":         ubusCmd,
				"message":         "当前为本地只读模式，未触发断网深度扫频。日常不断网可使用「刷新邻区」获取在线测量与历史累计小区。",
			})
			return
		}
		if !req.Confirmed {
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":              true,
				"dry_run":         true,
				"readonly_locked": false,
				"summary":         summary,
				"command":         ubusCmd,
				"message":         "该操作会短暂中断当前 5G 上网连接，确认后开始扫描。",
			})
			return
		}

		startCtx, startCancel := context.WithTimeout(r.Context(), 12*time.Second)
		out, err := collector.runCommand(startCtx, ubusCmd)
		startCancel()
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{
				"ok":      false,
				"message": "启动深度扫频失败: " + err.Error(),
			})
			return
		}

		// Poll nwinfo_m_netselect_status every 3s until m_netselect_status != "manual_selecting" (up to 120s)
		deadline := time.Now().Add(120 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case <-r.Context().Done():
				writeJSON(w, http.StatusRequestTimeout, map[string]any{"ok": false, "message": "扫描等待已取消"})
				return
			case <-time.After(3 * time.Second):
			}
			stCtx, stCancel := context.WithTimeout(r.Context(), 8*time.Second)
			stRaw, stErr := collector.runCommand(stCtx, `ubus call zte_nwinfo_api nwinfo_m_netselect_status '{}' 2>/dev/null`)
			stCancel()
			if stErr != nil {
				continue
			}
			var st struct {
				Status string `json:"m_netselect_status"`
			}
			if json.Unmarshal([]byte(stRaw), &st) == nil && st.Status != "manual_selecting" {
				break
			}
		}

		// Fetch scanned 5G neighbor results
		resCtx, resCancel := context.WithTimeout(r.Context(), 10*time.Second)
		nbrRaw, nbrErr := collector.runCommand(resCtx, `ubus call zte_nwinfo_api nwinfo_get_nr5g_nbr_contents '{}' 2>/dev/null`)
		resCancel()
		if nbrErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "message": "读取扫描结果失败: " + nbrErr.Error()})
			return
		}
		var nbrResp struct {
			Contents string `json:"nr5g_nbr_contents"`
		}
		_ = json.Unmarshal([]byte(nbrRaw), &nbrResp)
		scanned := ParseDeepScanNRNeighbors(nbrResp.Contents, time.Now().Format("15:04:05"))
		merged := collector.MergeDeepScanNeighbors(scanned)

		pctx, pc := context.WithTimeout(r.Context(), 10*time.Second)
		collector.PollOnce(pctx)
		pc()

		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"scanned":   len(scanned),
			"neighbors": merged,
			"output":    strings.TrimSpace(out),
			"message":   fmt.Sprintf("深度扫描完成，本次扫到 %d 个 5G 小区，已合并至邻区列表。", len(scanned)),
		})
	}))

	mux.HandleFunc("/api/action", requireAPIAuth(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST required"})
			return
		}
		var req ActionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的请求参数"})
			return
		}
		summary, cmd, err := buildActionPlan(req)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if cfg.ReadOnly {
			writeJSON(w, http.StatusOK, ActionResponse{
				OK:             true,
				DryRun:         true,
				ReadOnlyLocked: true,
				Action:         req.Action,
				Summary:        summary,
				Command:        cmd,
				Message:        "当前为只读模式，参数校验通过，未向设备写入任何改动。",
			})
			return
		}
		if !req.Confirmed {
			writeJSON(w, http.StatusOK, ActionResponse{
				OK:             true,
				DryRun:         true,
				ReadOnlyLocked: false,
				Action:         req.Action,
				Summary:        summary,
				Command:        cmd,
				Message:        "请二次确认后再正式下发该指令。",
			})
			return
		}
		pctx, pc := context.WithTimeout(r.Context(), 30*time.Second)
		defer pc()
		out, err := collector.runCommand(pctx, cmd)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, ActionResponse{
				OK:      false,
				Action:  req.Action,
				Summary: summary,
				Command: cmd,
				Message: "下发失败: " + err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, ActionResponse{
			OK:      true,
			DryRun:  false,
			Action:  req.Action,
			Summary: summary,
			Command: cmd,
			Output:  strings.TrimSpace(out),
			Message: "指令已下发并执行完成。",
		})
	}))

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	loginBytes, err := fs.ReadFile(sub, "login.html")
	if err != nil {
		log.Fatal(err)
	}
	fileServer := http.FileServer(http.FS(sub))

	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		if auth.IsAuthenticated(r) {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(loginBytes)
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/argon/") || p == "/styles.css" {
			if p == "/styles.css" {
				w.Header().Set("Cache-Control", "no-cache")
			}
			fileServer.ServeHTTP(w, r)
			return
		}
		if p == "/login.html" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		if !auth.IsAuthenticated(r) {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		cancel()
		sctx, sc := context.WithTimeout(context.Background(), 3*time.Second)
		defer sc()
		_ = srv.Shutdown(sctx)
	}()

	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}

var reTtydCred = regexp.MustCompile(`-c\s+['"]?([^\s'"\\]+:[^\s'"\\]+)['"]?`)

func detectLocalTtydAuth(initPath string) string {
	b, err := os.ReadFile(initPath)
	if err != nil {
		return ""
	}
	if m := reTtydCred.FindSubmatch(b); len(m) >= 2 {
		return string(m[1])
	}
	return ""
}
