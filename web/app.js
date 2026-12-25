(() => {
  const state = {
    snap: null,
    sms: [],
    smsLoaded: false,
    smsLoading: false,
    smsFilter: "all",
    smsActiveNumber: "",
    smsBatchThreads: false,
    smsSelectedThreads: new Set(),
    smsBatchMsgs: false,
    smsSelectedMsgs: new Set(),
    smsAutoReadTried: new Set(),
    traffic: null,
    trafficFormsHydrated: false,
    trafficSmsRecords: [],
    trafficSmsLoaded: false,
    charThemeView: null,
    chartMode: "speed",
    view: "overview",
    maskSensitive: true,
    pendingAction: null,
    formsHydrated: false,
  };

  const VIEW_GROUP = {
    overview: "status",
    devices: "status",
    cellular: "cellular",
    bandlock: "cellular",
    traffic: "cellular",
    sms: "cellular",
    network: "network",
    firewall: "network",
    system: "system",
    terminal: "system",
    settings: "system",
  };

  const $ = (id) => document.getElementById(id);

  // ---------- Official Argon Appearance Mode (light / dark / normal) ----------
  const appearanceBox = $("argon-appearance");
  function getArgonMode() {
    return document.documentElement.getAttribute("data-argon-mode") || "dark";
  }
  function setArgonMode(mode) {
    if (mode !== "light" && mode !== "dark" && mode !== "normal") mode = "dark";
    document.documentElement.setAttribute("data-argon-mode", mode);
    appearanceBox.setAttribute("data-mode", mode);
    try { localStorage.setItem("argon-mode", mode); } catch (_) {}
    document.querySelectorAll("#theme-tri-toggle [data-theme-pref]").forEach((btn) => {
      btn.classList.toggle("cbi-button-apply", btn.dataset.themePref === mode);
    });
  }
  $("argon-theme-btn").addEventListener("click", () => {
    const order = ["dark", "light", "normal"];
    const next = order[(order.indexOf(getArgonMode()) + 1) % order.length];
    setArgonMode(next);
    const names = { dark: "深色模式", light: "浅色模式", normal: "跟随系统" };
    showToast(names[next]);
  });
  document.querySelectorAll("#theme-tri-toggle [data-theme-pref]").forEach((btn) => {
    btn.addEventListener("click", () => setArgonMode(btn.dataset.themePref));
  });
  setArgonMode(getArgonMode());

  // ---------- Character Accent Theme (Yu, Junwei, Reserved Sui Siblings + Optional Accent Toggle) ----------
  function applyCharThemeDOM(id, applyAccent) {
    if (!id) return;
    const useAccent = applyAccent !== false && id !== "minimal";
    document.documentElement.setAttribute("data-char-theme", useAccent ? id : "minimal");
    try {
      localStorage.setItem("argon-char-theme", id);
      localStorage.setItem("argon-apply-accent", applyAccent !== false ? "1" : "0");
    } catch (_) {}
  }

  function renderCharThemeSettings(view) {
    state.charThemeView = view;
    if (!view || !view.active) return;
    const applyAccent = view.apply_accent !== false;
    applyCharThemeDOM(view.active.id, applyAccent);

    const grid = $("char-theme-grid");
    const resWrap = $("char-reserved-wrap");
    const resGrid = $("char-reserved-grid");
    const resSummary = $("char-reserved-summary");
    const desc = $("char-theme-desc");
    const accentRow = $("char-accent-row");
    const fitRow = $("char-fit-row");
    if (!grid) return;

    const renderBtn = (t) => {
      const isAct = t.id === view.active_id;
      const pending = (!t.is_minimal && !t.has_image) ? '<span class="char-pending">待放图</span>' : "";
      return `<button type="button" class="cbi-button char-theme-btn ${isAct ? "cbi-button-apply" : ""}" data-char-pick="${esc(t.id)}" title="${esc(t.name)}（${esc(t.palette_name)} ${esc(t.primary)}）">
        <span class="char-swatch" style="background:${esc(t.primary)}"></span>
        <span>${esc(t.name)}</span>
        ${pending}
      </button>`;
    };

    const allThemes = view.themes || [];
    const primaryThemes = allThemes
      .filter((t) => !t.is_reserved)
      .sort((a, b) => Number(Boolean(a.is_minimal)) - Number(Boolean(b.is_minimal)));
    const reservedThemes = allThemes.filter((t) => t.is_reserved);

    grid.innerHTML = primaryThemes.map(renderBtn).join("");
    if (reservedThemes.length > 0 && resWrap && resGrid) {
      resWrap.hidden = false;
      resSummary.textContent = `预留岁家扩展槽位：${reservedThemes.map((t) => t.name).join(" / ")}（放图后自动加入主栏）`;
      resGrid.innerHTML = reservedThemes.map(renderBtn).join("");
      if (reservedThemes.some((t) => t.id === view.active_id)) {
        resWrap.open = true;
      }
    } else if (resWrap) {
      resWrap.hidden = true;
    }

    document.querySelectorAll("[data-char-pick]").forEach((btn) => {
      btn.addEventListener("click", () => saveCharTheme({ active_id: btn.dataset.charPick }));
    });

    const cur = view.active;
    if (cur.is_minimal) {
      desc.textContent = `当前：${cur.name}（Argon 默认强调色 ${cur.primary}，登录页纯色极简无立绘）`;
      accentRow.hidden = true;
      fitRow.hidden = true;
    } else {
      const colorText = applyAccent
        ? `${cur.palette_name} ${cur.primary}`
        : `已关闭角色主题色，使用 Argon 默认蓝`;
      const imgState = cur.has_image
        ? `立绘已就绪（${cur.image_url}）`
        : `待放图（将 ${cur.expected_file} 放入 ${view.themes_dir}/ 后自动启用）`;
      desc.textContent = `当前：${cur.name}（${colorText}）| ${imgState}`;
      accentRow.hidden = false;
      fitRow.hidden = false;
      document.querySelectorAll("#char-accent-toggle [data-apply-accent]").forEach((btn) => {
        const want = btn.dataset.applyAccent === "1";
        btn.classList.toggle("cbi-button-apply", want === applyAccent);
      });
      document.querySelectorAll("#char-fit-toggle [data-fit-mode]").forEach((btn) => {
        btn.classList.toggle("cbi-button-apply", btn.dataset.fitMode === cur.fit_mode);
      });
    }
  }

  async function loadCharTheme() {
    try {
      const res = await fetch("/api/theme", { cache: "no-store" });
      if (!res.ok) return;
      const view = await res.json();
      renderCharThemeSettings(view);
    } catch (_) {}
  }

  async function saveCharTheme(payload) {
    const nextID = payload.active_id || (state.charThemeView && state.charThemeView.active_id) || "yu";
    const nextAcc = typeof payload.apply_accent === "boolean"
      ? payload.apply_accent
      : (state.charThemeView ? state.charThemeView.apply_accent : true);
    applyCharThemeDOM(nextID, nextAcc);
    try {
      const res = await fetch("/api/theme", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (res.status === 401) { redirectToLogin(); return; }
      const data = await res.json();
      if (!res.ok || !data.ok) { showToast(data.error || "切换主题失败"); return; }
      renderCharThemeSettings(data.theme);
      const cur = data.theme.active;
      if (typeof payload.apply_accent === "boolean") {
        showToast(payload.apply_accent ? `已应用「${cur.name}」代表色（${cur.palette_name}）` : "已恢复 Argon 默认蓝，保留角色立绘");
      } else if (payload.fit_mode) {
        showToast(`登录页适配已切换为 ${payload.fit_mode === "cover" ? "全幅铺满 (cover)" : "白底居中立绘 (contain)"}`);
      } else {
        showToast(`已切换至「${cur.name}」主题`);
      }
    } catch (err) {
      showToast("请求失败: " + err.message);
    }
  }

  document.querySelectorAll("#char-accent-toggle [data-apply-accent]").forEach((btn) => {
    btn.addEventListener("click", () => saveCharTheme({ apply_accent: btn.dataset.applyAccent === "1" }));
  });
  document.querySelectorAll("#char-fit-toggle [data-fit-mode]").forEach((btn) => {
    btn.addEventListener("click", () => saveCharTheme({ fit_mode: btn.dataset.fitMode }));
  });

  // ---------- Formatters (Zero middle-dot separators!) ----------
  function fmtBytes(b) {
    if (!Number.isFinite(b) || b <= 0) return "0 B";
    const u = ["B", "KB", "MB", "GB", "TB"];
    let i = 0;
    while (b >= 1024 && i < u.length - 1) { b /= 1024; i++; }
    return `${b.toFixed(i >= 3 ? 2 : 1)} ${u[i]}`;
  }
  function fmtSpeed(bytesPerSec) {
    const bps = Math.max(0, Number(bytesPerSec) || 0) * 8;
    if (bps >= 1e9) return `${(bps / 1e9).toFixed(2)} Gbps`;
    if (bps >= 1e6) return `${(bps / 1e6).toFixed(2)} Mbps`;
    if (bps >= 1e3) return `${(bps / 1e3).toFixed(1)} Kbps`;
    return `${Math.round(bps)} bps`;
  }
  function fmtDur(sec) {
    sec = Math.max(0, Math.floor(Number(sec) || 0));
    const d = Math.floor(sec / 86400);
    const h = Math.floor((sec % 86400) / 3600);
    const m = Math.floor((sec % 3600) / 60);
    if (d > 0) return `${d}天 ${h}小时 ${m}分`;
    if (h > 0) return `${h}小时 ${m}分`;
    return `${m}分 ${sec % 60}秒`;
  }
  function maskId(v) {
    if (!v) return "--";
    if (!state.maskSensitive || v.length <= 8) return v;
    return `${v.slice(0, 4)}****${v.slice(-4)}`;
  }
  function esc(s) {
    return String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }
  function rsrpGrade(rsrp) {
    if (rsrp === 0) return "无信号";
    if (rsrp >= -80) return "优秀";
    if (rsrp >= -90) return "良好";
    if (rsrp >= -100) return "一般";
    return "较弱";
  }
  function showToast(msg) {
    const t = $("toast");
    t.textContent = msg;
    t.hidden = false;
    clearTimeout(showToast._timer);
    showToast._timer = setTimeout(() => { t.hidden = true; }, 2000);
  }
  async function copyText(text, label) {
    try {
      await navigator.clipboard.writeText(text);
      showToast(label ? `已复制 ${label}` : "已复制");
    } catch {
      showToast(text);
    }
  }
  function renderLuciTable(el, rows) {
    el.innerHTML = rows.map(([k, v, opts = {}]) => {
      if (opts.raw) {
        return `<div class="tr"><div class="td left" width="33%">${k}</div><div class="td left">${v}</div></div>`;
      }
      const cls = ["td", "left", opts.code ? "code" : "", opts.copy ? "copyable" : ""].filter(Boolean).join(" ");
      const attr = opts.copy ? `data-copy="${esc(v)}" title="点击复制"` : "";
      return `<div class="tr"><div class="td left" width="33%">${k}</div><div class="${cls}" ${attr}>${esc(v)}</div></div>`;
    }).join("");
    el.querySelectorAll("[data-copy]").forEach((node) => {
      node.addEventListener("click", () => copyText(node.dataset.copy, ""));
    });
  }

  // ---------- Official Argon Sidebar & Mobile Drawer ----------
  const sidebar = $("mainmenu");
  const showSideBtn = $("show-side");
  const closeSideBtn = $("sidebar-close");
  const darkMask = $("dark-mask");
  const mainRight = document.querySelector(".main-right");

  function setMobileSidebar(open) {
    for (const el of [showSideBtn, sidebar, darkMask, mainRight]) {
      el.classList.toggle("active", open);
    }
    showSideBtn.setAttribute("aria-expanded", String(open));
  }
  showSideBtn.addEventListener("click", () => setMobileSidebar(true));
  closeSideBtn.addEventListener("click", () => setMobileSidebar(false));
  darkMask.addEventListener("click", () => setMobileSidebar(false));

  function openMenuGroup(groupName) {
    document.querySelectorAll("#mainmenu .nav > li.slide").forEach((li) => {
      const btn = li.querySelector("button.menu");
      const ul = li.querySelector("ul.slide-menu");
      const match = btn && btn.dataset.group === groupName;
      li.classList.toggle("active", match);
      if (btn) {
        btn.classList.toggle("active", match);
        btn.setAttribute("aria-expanded", String(match));
      }
      if (ul) {
        ul.classList.toggle("active", match);
        ul.style.display = match ? "block" : "none";
      }
    });
  }

  document.querySelectorAll("#mainmenu .nav > li.slide > button.menu").forEach((btn) => {
    btn.addEventListener("click", () => {
      const expanded = btn.getAttribute("aria-expanded") === "true";
      if (expanded) {
        btn.setAttribute("aria-expanded", "false");
        btn.classList.remove("active");
        btn.parentElement.classList.remove("active");
        const ul = btn.nextElementSibling;
        if (ul) { ul.classList.remove("active"); ul.style.display = "none"; }
      } else {
        openMenuGroup(btn.dataset.group);
      }
    });
  });

  function redirectToLogin() {
    const hash = window.location.hash || "";
    window.location.replace("/login" + hash);
  }

  function switchView(name, syncHash = true) {
    if (!VIEW_GROUP[name]) name = "overview";
    state.view = name;
    openMenuGroup(VIEW_GROUP[name]);

    document.querySelectorAll(".panel-view").forEach((v) => {
      const active = v.id === `view-${name}`;
      v.classList.toggle("is-active", active);
      v.hidden = !active;
    });
    document.querySelectorAll("#mainmenu .slide-menu li").forEach((li) => {
      const a = li.querySelector("a[data-view]");
      const active = a && a.dataset.view === name;
      li.classList.toggle("active", active);
      if (a) {
        if (active) a.setAttribute("aria-current", "page");
        else a.removeAttribute("aria-current");
      }
    });

    if (syncHash && window.location.hash !== `#${name}`) {
      history.pushState(null, "", `#${name}`);
    }

    setMobileSidebar(false);
    if (mainRight) mainRight.scrollTo({ top: 0, behavior: "instant" });
    window.scrollTo({ top: 0, behavior: "instant" });
    if (name === "sms") {
      if (!state.smsLoaded) {
        loadSMS(false);
      } else {
        requestAnimationFrame(() => {
          const chatBody = $("sms-chat-body");
          if (chatBody) chatBody.scrollTop = chatBody.scrollHeight;
        });
      }
    }
    if (name === "traffic") {
      loadTraffic();
      if (!state.trafficSmsLoaded) scanTrafficSMS(false);
    }
    if (name === "terminal") {
      const frame = $("terminal-frame");
      if (frame && !frame.getAttribute("src")) {
        frame.setAttribute("src", "/terminal/");
      }
    }
    if (name === "settings") {
      loadAuthInfo();
      loadCharTheme();
    }
  }

  window.addEventListener("hashchange", () => {
    const h = window.location.hash.replace(/^#/, "");
    if (VIEW_GROUP[h] && h !== state.view) {
      switchView(h, false);
    }
  });

  document.querySelectorAll("#mainmenu a[data-view]").forEach((a) => {
    a.addEventListener("click", (e) => {
      e.preventDefault();
      switchView(a.dataset.view);
    });
  });
  $("brand-home").addEventListener("click", (e) => { e.preventDefault(); switchView("overview"); });
  $("mobile-brand").addEventListener("click", (e) => { e.preventDefault(); switchView("overview"); });

  // ---------- Modals ----------
  function addLightDismissFallback(dlg) {
    if ("closedBy" in HTMLDialogElement.prototype) return;
    const outside = (e) => {
      const r = dlg.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    };
    let downOut = false;
    dlg.addEventListener("pointerdown", (e) => { downOut = outside(e); });
    dlg.addEventListener("pointerup", (e) => { if (downOut && outside(e)) dlg.close(); });
  }
  const actionDialog = $("action-dialog");
  const composeDialog = $("compose-dialog");
  addLightDismissFallback(actionDialog);
  addLightDismissFallback(composeDialog);
  actionDialog.addEventListener("close", () => { actionDialog.returnValue = ""; state.pendingAction = null; });
  composeDialog.addEventListener("close", () => { composeDialog.returnValue = ""; });
  document.querySelectorAll("[data-close-dialog]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const dlg = $(btn.dataset.closeDialog);
      if (dlg && dlg.open) dlg.close();
    });
  });

  function openActionDialog(opts) {
    state.pendingAction = Object.assign({ done: false }, opts);
    $("action-title").textContent = opts.title || "确认操作";
    $("action-summary").textContent = opts.summary || "";
    $("action-cmd").textContent = opts.command || "";
    const resBox = $("action-result");
    resBox.hidden = true;
    resBox.className = "alert-message notice";
    const cancelBtn = $("action-cancel");
    const confirmBtn = $("action-confirm");
    cancelBtn.hidden = false;
    cancelBtn.disabled = false;
    cancelBtn.textContent = "取消";
    confirmBtn.disabled = false;
    confirmBtn.textContent = opts.confirmLabel || "确认执行";
    actionDialog.showModal();
  }

  $("btn-open-compose").addEventListener("click", () => composeDialog.showModal());

  async function requestActionPreview(action, params) {
    try {
      const res = await fetch("/api/action", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action, params, confirmed: false }),
      });
      if (res.status === 401) { redirectToLogin(); return; }
      const data = await res.json();
      if (!res.ok) { showToast(data.error || "参数无效"); return; }
      openActionDialog({
        action,
        params,
        data,
        title: data.readonly_locked ? "命令预览（只读模式）" : "确认操作",
        summary: data.summary || action,
        command: data.command || "",
        confirmLabel: data.readonly_locked ? "校验命令" : "确认执行",
        runningLabel: "执行中...",
      });
    } catch (err) {
      showToast("请求失败: " + err.message);
    }
  }

  $("action-confirm").addEventListener("click", async () => {
    if (!state.pendingAction) return;
    if (state.pendingAction.done) {
      actionDialog.close();
      return;
    }
    const { action, params, customEndpoint, customPayload, runningLabel } = state.pendingAction;
    const resBox = $("action-result");
    const cancelBtn = $("action-cancel");
    const confirmBtn = $("action-confirm");
    try {
      cancelBtn.disabled = true;
      confirmBtn.disabled = true;
      confirmBtn.textContent = runningLabel || "执行中...";
      const endpoint = customEndpoint || "/api/action";
      const payload = customPayload
        ? Object.assign({}, customPayload, { confirmed: true })
        : { action, params, confirmed: true };
      if (customEndpoint === "/api/traffic/calibrate-sms") {
        resBox.hidden = false;
        resBox.className = "alert-message notice";
        resBox.textContent = "正在发送查询短信并等待运营商回复（最多 48 秒）...";
      } else if (customEndpoint === "/api/cellular/scan-neighbors") {
        resBox.hidden = false;
        resBox.className = "alert-message notice";
        resBox.textContent = "正在执行 5G 深度全频扫描（期间网络会短暂断开，预计 30 至 90 秒）...";
      }
      const res = await fetch(endpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (res.status === 401) { redirectToLogin(); return; }
      const data = await res.json();
      resBox.hidden = false;
      resBox.textContent = data.message + (data.output ? `\n${data.output}` : "");
      resBox.className = "alert-message " + (!data.ok ? "error" : "notice");
      if (data.traffic) {
        renderTraffic(data.traffic);
      }
      if (data.ok) {
        state.pendingAction.done = true;
        cancelBtn.hidden = true;
        confirmBtn.disabled = false;
        confirmBtn.textContent = data.readonly_locked ? "关闭" : "完成";
        confirmBtn.focus();
        if (!data.readonly_locked) {
          if (action === "sms_batch_delete" || action === "sms_delete") {
            state.smsSelectedThreads.clear();
            state.smsSelectedMsgs.clear();
            state.smsBatchThreads = false;
            state.smsBatchMsgs = false;
          }
          if (action === "sms_send") {
            const qBox = $("inp-sms-quick");
            if (qBox) { qBox.value = ""; $("sms-quick-count").textContent = "0 字"; }
          }
          setTimeout(() => {
            fetchSnapshot(true);
            if (action && action.startsWith("sms_")) loadSMS(true);
            if (customEndpoint === "/api/traffic/calibrate-sms") {
              loadTraffic();
              scanTrafficSMS(true);
            }
          }, 600);
        }
      } else {
        cancelBtn.hidden = false;
        cancelBtn.disabled = false;
        cancelBtn.textContent = "关闭";
        confirmBtn.disabled = false;
        confirmBtn.textContent = "重试";
      }
    } catch (err) {
      resBox.hidden = false;
      resBox.className = "alert-message error";
      resBox.textContent = "通信错误: " + err.message;
      cancelBtn.hidden = false;
      cancelBtn.disabled = false;
      cancelBtn.textContent = "关闭";
      confirmBtn.disabled = false;
      confirmBtn.textContent = "重试";
    }
  });

  // ---------- Chart ----------
  function renderChart(history) {
    const svg = $("live-chart");
    const legend = $("chart-legend");
    if (!history || history.length < 2) {
      svg.innerHTML = `<text x="340" y="94" text-anchor="middle" fill="currentColor" opacity="0.5" font-size="12">等待采样...</text>`;
      legend.innerHTML = "";
      return;
    }
    const W = 680, H = 180, PAD_L = 44, PAD_R = 12, PAD_T = 14, PAD_B = 14;
    let s1 = [], s2 = [], l1 = "", l2 = "", c1 = "var(--primary)", c2 = "var(--success)", fmtA = (v) => v.toFixed(1), fmtV = (v) => v.toFixed(2);
    if (state.chartMode === "speed") {
      s1 = history.map((h) => (h.rx_bps * 8) / 1e6);
      s2 = history.map((h) => (h.tx_bps * 8) / 1e6);
      l1 = "下行"; l2 = "上行";
      fmtA = (v) => v.toFixed(1);
      fmtV = (v) => `${v.toFixed(2)} Mbps`;
    } else if (state.chartMode === "signal") {
      s1 = history.map((h) => h.rsrp);
      s2 = history.map((h) => h.sinr);
      l1 = "RSRP (dBm)"; l2 = "SINR (dB)";
      fmtA = (v) => v.toFixed(0);
      fmtV = (v) => v.toFixed(1);
    } else {
      s1 = history.map((h) => h.cpu_temp);
      l1 = "CPU 温度";
      fmtA = (v) => `${v.toFixed(0)}°`;
      fmtV = (v) => `${v.toFixed(0)}°C`;
    }

    const all = s2.length ? s1.concat(s2) : s1;
    let minV = state.chartMode === "speed" ? 0 : Math.min(...all);
    let maxV = Math.max(...all);
    if (maxV - minV < 1) { maxV += 1; minV = state.chartMode === "speed" ? 0 : minV - 1; }
    const span = maxV - minV;
    maxV += span * 0.1;
    if (state.chartMode !== "speed") minV -= span * 0.1;

    const plotW = W - PAD_L - PAD_R, plotH = H - PAD_T - PAD_B;
    const pts = (arr) => arr.map((v, i) => [
      PAD_L + (i / (arr.length - 1)) * plotW,
      PAD_T + (1 - (v - minV) / (maxV - minV)) * plotH,
    ]);
    const p1 = pts(s1).map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(" ");
    const area1 = `${PAD_L},${H - PAD_B} ${p1} ${(W - PAD_R).toFixed(1)},${H - PAD_B}`;
    const p2Svg = s2.length
      ? `<polyline fill="none" stroke="${c2}" stroke-width="1.6" stroke-linejoin="round" points="${pts(s2).map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(" ")}"/>`
      : "";

    const ticks = [0, 0.5, 1].map((f) => {
      const y = PAD_T + f * plotH;
      const val = maxV - f * (maxV - minV);
      return `<line x1="${PAD_L}" y1="${y.toFixed(1)}" x2="${W - PAD_R}" y2="${y.toFixed(1)}" stroke="currentColor" stroke-opacity="0.1"/>
        <text x="${PAD_L - 6}" y="${(y + 3.5).toFixed(1)}" text-anchor="end" fill="currentColor" opacity="0.55" font-size="10.5">${fmtA(val)}</text>`;
    }).join("");

    svg.innerHTML = `${ticks}<polygon points="${area1}" fill="${c1}" fill-opacity="0.14"/><polyline fill="none" stroke="${c1}" stroke-width="2" stroke-linejoin="round" points="${p1}"/>${p2Svg}`;

    const last1 = s1[s1.length - 1], last2 = s2.length ? s2[s2.length - 1] : null;
    legend.innerHTML = `
      <div class="legend-items num">
        <span class="legend-item"><i class="legend-swatch" style="background:${c1}"></i>${l1}: <strong>${fmtV(last1)}</strong></span>
        ${last2 !== null ? `<span class="legend-item"><i class="legend-swatch" style="background:${c2}"></i>${l2}: <strong>${fmtV(last2)}</strong></span>` : ""}
      </div>
      <span class="num">峰值 ${fmtV(Math.max(...s1))}（${history.length} 次采样）</span>
    `;
  }

  document.querySelectorAll("[data-chart]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.chartMode = btn.dataset.chart;
      document.querySelectorAll("[data-chart]").forEach((b) => b.classList.toggle("cbi-button-apply", b === btn));
      if (state.snap) renderChart(state.snap.history);
    });
  });

  // ---------- Render Snapshot ----------
  function render(s) {
    state.snap = s;

    const banner = $("poll-error-banner");
    if (s.poll_error) {
      banner.textContent = "采集异常: " + s.poll_error;
      banner.hidden = false;
    } else {
      banner.hidden = true;
    }

    const carriers = s.cellular.carriers || [];
    const totalBW = carriers.reduce((a, c) => a + (c.bandwidth_mhz || 0), 0) || s.cellular.nr5g_bandwidth || 0;
    const bandsStr = carriers.map((c) => c.band).filter(Boolean).join("+") || s.cellular.wan_active_band || "";
    const ratRaw = (s.cellular.network_type || "").trim();
    const ratLabel = ratRaw
      ? (/^(5G|4G|3G|2G|LTE)/i.test(ratRaw) ? ratRaw : `5G ${ratRaw}`)
      : "未注册";
    $("ind-signal").textContent = [ratLabel, bandsStr, totalBW > 0 ? `${totalBW} MHz` : ""].filter(Boolean).join(" | ");
    const indMode = $("ind-mode");
    indMode.hidden = !s.read_only;
    if (s.read_only) {
      indMode.textContent = "只读模式";
      indMode.setAttribute("data-style", "inactive");
    }
    const roRow = $("settings-readonly-row");
    if (roRow) roRow.hidden = !s.read_only;

    $("nav-device-count").textContent = s.lan.access_total_num || (s.lan.clients ? s.lan.clients.length : 0);
    const unreadNum = s.sms.sms_dev_unread_num || 0;
    const smsBadge = $("nav-sms-unread");
    smsBadge.textContent = unreadNum;
    smsBadge.hidden = unreadNum <= 0;

    // Overview: LuCI System Table (concise health summary)
    renderLuciTable($("overview-system-table"), [
      ["主机名", `${s.device.manufacturer || "ZTE"} ${s.device.model_name || "G5TS"}`],
      ["型号 / 芯片", `${s.device.hardware_version || "--"} (${s.device.soc_id || "ZX298501"})`, { code: true }],
      ["固件版本", s.device.firmware_version || "--", { code: true }],
      ["本地时间", s.collected_at, { code: true }],
      ["运行时间", fmtDur(s.device.uptime_sec)],
    ]);

    // Overview: LuCI Runtime Health Progress Bars (Memory / CPU Load / CPU Temp — zero redundancy)
    const memTotMB = Math.max(1, Math.round(s.device.mem_total_kb / 1024));
    const memAvailMB = Math.round(s.device.mem_avail_kb / 1024);
    const memUsedMB = Math.max(0, memTotMB - memAvailMB);
    const memPct = Math.min(100, Math.round((memUsedMB / memTotMB) * 100));

    const cpuUsage = Math.min(100, Math.max(0, Number(s.device.cpu_usage_pct) || 0));
    const cpuUsagePct = Math.round(cpuUsage);
    const cpuUsageLabel = `${cpuUsage.toFixed(1)}%`;

    const rfMax = Math.max(s.thermal.rf_main, s.thermal.rf_1, s.thermal.rf_2, s.thermal.rf_3);
    const cpuPct = Math.min(100, Math.max(0, s.thermal.cpu_temp));

    renderLuciTable($("overview-memory-table"), [
      ["内存使用", `<div class="cbi-progressbar" title="${memUsedMB} MB / ${memTotMB} MB（可用 ${memAvailMB} MB，${memPct}%）"><div style="width:${memPct}%"></div></div>`, { raw: true }],
      ["CPU 负载", `<div class="cbi-progressbar" title="${cpuUsageLabel}"><div style="width:${cpuUsagePct}%"></div></div>`, { raw: true }],
      ["CPU 温度", `<div class="cbi-progressbar" title="${s.thermal.cpu_temp}°C（射频最高 ${rfMax}°C / PMU ${s.thermal.pmu_adc}°C）"><div style="width:${cpuPct}%"></div></div>`, { raw: true }],
    ]);

    // Overview: Official Argon ifacebox summary cards (balanced 5 rows each)
    const pcc = (s.cellular.carriers || [])[0] || { rsrp: 0, sinr: 0, rsrq: 0 };
    const dayB = (s.traffic.day_rx_bytes || 0) + (s.traffic.day_tx_bytes || 0);
    const monB = (s.traffic.month_rx_bytes || 0) + (s.traffic.month_tx_bytes || 0);
    const allB = (s.traffic.total_rx_bytes || 0) + (s.traffic.total_tx_bytes || 0);
    const radioBrief = [ratLabel, bandsStr, totalBW > 0 ? `${totalBW} MHz` : ""].filter(Boolean).join(" | ");
    let monthBrief = `本机月用 ${fmtBytes(monB)}`;
    if (state.traffic && state.traffic.calibrated && state.traffic.effective_remain_bytes >= 0) {
      monthBrief = state.traffic.overage_bytes > 0
        ? `已超出 ${fmtBytes(state.traffic.overage_bytes)}`
        : `剩余 ${fmtBytes(state.traffic.effective_remain_bytes)} / ${fmtBytes(state.traffic.effective_total_bytes)}`;
    }

    $("overview-network-boxes").innerHTML = `
      <div class="ifacebox">
        <div class="ifacebox-head active"><strong>5G 上行链路 (${esc(s.wan.interface || "wan1")})</strong></div>
        <div class="ifacebox-body">
          <div class="iface-row"><span class="iface-label">连接状态</span><span class="iface-val">${s.wan.connect_status === "ipv4_ipv6_connected" ? "IPv4 / IPv6 已连接" : esc(s.wan.connect_status || "--")}</span></div>
          <div class="iface-row"><span class="iface-label">IPv4 地址</span><span class="iface-val code">${esc(s.wan.ipv4 || "--")}</span></div>
          <div class="iface-row"><span class="iface-label">IPv6 地址</span><span class="iface-val code" title="${esc(s.wan.ipv6 || "")}">${esc(s.wan.ipv6 || "--")}</span></div>
          <div class="iface-row"><span class="iface-label">APN</span><span class="iface-val code">${esc(s.wan.apn_name || "--")}</span></div>
          <div class="iface-row"><span class="iface-label">实时速率</span><span class="iface-val num">下行 ${fmtSpeed(s.traffic.real_rx_speed)} / 上行 ${fmtSpeed(s.traffic.real_tx_speed)}</span></div>
        </div>
      </div>
      <div class="ifacebox">
        <div class="ifacebox-head"><strong>5G 信号与流量摘要</strong></div>
        <div class="ifacebox-body">
          <div class="iface-row"><span class="iface-label">制式与频段</span><span class="iface-val code">${esc(radioBrief || "--")}</span></div>
          <div class="iface-row"><span class="iface-label">主载波信号</span><span class="iface-val num">RSRP ${pcc.rsrp} dBm (${rsrpGrade(pcc.rsrp)}) / SINR ${pcc.sinr} dB</span></div>
          <div class="iface-row"><span class="iface-label">本月流量</span><span class="iface-val num" id="ov-month-brief">${monthBrief}</span></div>
          <div class="iface-row"><span class="iface-label">今日流量</span><span class="iface-val num">${fmtBytes(dayB)}</span></div>
          <div class="iface-row"><span class="iface-label">历史总流量</span><span class="iface-val num">${fmtBytes(allB)}</span></div>
        </div>
      </div>
    `;

    renderChart(s.history);

    // NR-CA Table
    $("nrca-summary").textContent = `Cell ID ${s.cellular.nr5g_cell_id || "--"} | TAC ${s.cellular.lac_code || "--"} | 聚合 ${totalBW} MHz`;
    $("nrca-tbody").innerHTML = (s.cellular.carriers || []).map((c) => `
      <tr class="tr">
        <td class="td code">${esc(c.role)}</td>
        <td class="td code"><strong>${esc(c.band)}</strong></td>
        <td class="td code">${c.pci}</td>
        <td class="td code">${c.arfcn}</td>
        <td class="td num">${c.bandwidth_mhz} MHz</td>
        <td class="td">${c.ul_enabled ? "启用" : "关闭"}</td>
        <td class="td num">${c.rsrp.toFixed(1)} dBm (${rsrpGrade(c.rsrp)})</td>
        <td class="td num">${c.rsrq.toFixed(1)} dB</td>
        <td class="td num">${c.sinr.toFixed(1)} dB</td>
        <td class="td num">${c.rssi.toFixed(1)} dBm</td>
      </tr>
    `).join("") || `<tr class="tr"><td class="td empty-state" colspan="10">暂无载波数据</td></tr>`;

    // Switch Ports & Devices
    $("switch-ports").innerHTML = (s.lan.switch_ports || []).map((p) =>
      `<span class="port-chip ${p.link ? "is-up" : ""}"><span class="port-dot"></span><span class="num">端口 ${p.port} (${p.link ? "已连接" : "未连接"})</span></span>`
    ).join("");
    renderDevices();

    // Cellular SIM & Subscription Card
    const simStateText = s.sim.sim_states === "modem_init_complete" ? "已就绪" : (s.sim.sim_states || "--");
    const plmn = [s.sim.mcc, s.sim.mnc].filter(Boolean).join("-");
    const ambrText = (s.wan.dl_ambr_kbps || s.wan.ul_ambr_kbps)
      ? `下行 ${(s.wan.dl_ambr_kbps / 1e6).toFixed(2)} Gbps / 上行 ${(s.wan.ul_ambr_kbps / 1e6).toFixed(2)} Gbps`
      : "--";
    const roamText = s.sim.roam === "1" ? "漫游中" : "本地网络";
    renderLuciTable($("cellular-sim-table"), [
      ["运营商", `${s.sim.operator_fullname || s.sim.operator || "--"}${plmn ? ` (${plmn})` : ""}`],
      ["SIM 卡槽 / 状态", `卡槽 ${s.sim.current_sim_slot || "1"}（${simStateText}）`],
      ["签约速率 (AMBR)", ambrText, { num: true }],
      ["QoS 等级 (QCI)", s.wan.qci ? `QCI ${s.wan.qci}` : "--", { code: true }],
      ["漫游状态", roamText],
      ["IMSI", maskId(s.sim.imsi), { code: true }],
      ["ICCID", maskId(s.sim.iccid), { code: true }],
      ["本机号码", maskId(s.sim.msisdn), { code: true }],
    ]);

    // Cellular & Bandlock
    $("cur-sa-bands").textContent = s.cellular.nr5g_sa_band_lock || "--";
    $("cur-cell-lock").textContent = s.cellular.lock_nr_cell ? `已锁定 (${s.cellular.lock_nr_cell})` : "未锁定";

    if (!state.formsHydrated) {
      $("sel-net-select").value = s.cellular.net_select || "Only_5G";
      $("sel-antenna").value = s.cellular.antenna_state || "internal";
      $("sel-sim-slot").value = s.sim.current_sim_slot || "1";
      $("sel-dns-mode").value = s.wan.dns_mode || "auto";
      $("inp-dns1").value = s.wan.ipv4_dns_prefer || "";
      $("inp-dns2").value = s.wan.ipv4_dns_standby || "";
      $("inp-dmz-ip").value = s.security.dmz_ip || "";
      const activeBands = new Set((s.cellular.nr5g_sa_band_lock || "").split(",").map((x) => x.trim()));
      document.querySelectorAll("#sa-band-chips input").forEach((cb) => { cb.checked = activeBands.has(cb.value); });
      state.formsHydrated = true;
    }

    const nbrs = s.cellular.neighbors || [];
    const srcLabelMap = {
      active: "在线活跃",
      deep_scan: "深度扫描",
      history: "历史活跃",
      rrc: "在线邻区",
    };
    $("nbr-count").textContent = `共 ${nbrs.length} 个`;
    $("nbr-tbody").innerHTML = nbrs.map((n) => {
      const bandStr = n.band || s.cellular.wan_active_band || "--";
      const rsrpStr = n.has_rsrp ? `${n.rsrp.toFixed(1)} dBm (${rsrpGrade(n.rsrp)})` : "--";
      const qualStr = n.has_qual ? `${n.rsrq.toFixed(1)} dB / ${n.sinr.toFixed(1)} dB` : "--";
      const statusStr = n.role ? `当前 ${n.role}` : (srcLabelMap[n.source] || "在线邻区");
      return `<tr class="tr">
        <td class="td code"><strong>${esc(bandStr)}</strong></td>
        <td class="td code"><strong>${n.pci}</strong></td>
        <td class="td code">${n.arfcn}</td>
        <td class="td num">${rsrpStr}</td>
        <td class="td num">${qualStr}</td>
        <td class="td">${esc(statusStr)}</td>
        <td class="td code">${esc(n.last_seen || "--")}</td>
        <td class="td right"><button type="button" class="cbi-button" data-fill-band="${esc(bandStr)}" data-fill-pci="${n.pci}" data-fill-arfcn="${n.arfcn}">填入锁小区</button></td>
      </tr>`;
    }).join("") || `<tr class="tr"><td class="td empty-state" colspan="8">暂无邻区</td></tr>`;

    $("nbr-tbody").querySelectorAll("[data-fill-pci]").forEach((btn) => {
      btn.addEventListener("click", () => {
        $("inp-lock-band").value = (btn.dataset.fillBand || s.cellular.wan_active_band || "78").replace(/^n/i, "");
        $("inp-lock-pci").value = btn.dataset.fillPci;
        $("inp-lock-arfcn").value = btn.dataset.fillArfcn;
        switchView("bandlock");
        showToast(`已填入 ${btn.dataset.fillBand || ""} PCI ${btn.dataset.fillPci}`);
      });
    });

    // SMS meta (no middle dots)
    $("sms-cap-desc").textContent = `机身 ${s.sms.sms_nv_rev_total}/${s.sms.sms_nv_total}，未读 ${unreadNum} 条，SIM 容量 ${s.sms.sms_sim_total}`;

    // Network & Firewall
    renderLuciTable($("net-wan-table"), [
      ["接口名称", s.wan.interface || "wan1", { code: true }],
      ["连接状态", s.wan.connect_status === "ipv4_ipv6_connected" ? "IPv4 / IPv6 已连接" : (s.wan.connect_status || "--")],
      ["APN", s.wan.apn_name || "--", { code: true }],
      ["IPv4 地址", s.wan.ipv4 || "--", { code: true, copy: true }],
      ["IPv4 网关", s.wan.ipv4_gateway || "--", { code: true, copy: true }],
      ["IPv4 DNS", `${s.wan.ipv4_dns_prefer || "--"} / ${s.wan.ipv4_dns_standby || "--"}`, { code: true }],
      ["IPv6 地址", s.wan.ipv6 || "--", { code: true, copy: true }],
      ["IPv6 DNS", `${s.wan.ipv6_dns_prefer || "--"} / ${s.wan.ipv6_dns_standby || "--"}`, { code: true }],
    ]);

    renderLuciTable($("router-dhcp-table"), [
      ["LAN 网关", s.lan.lan_addr || "--", { code: true }],
      ["子网掩码", s.lan.lan_netmask || "--", { code: true }],
      ["DHCP 地址池", `${s.lan.dhcp_start || "--"} - ${s.lan.dhcp_end || "--"}`, { code: true }],
      ["租约时间", s.lan.leasetime ? `${Math.round(Number(s.lan.leasetime) / 3600)} 小时` : "--"],
      ["MTU", s.lan.mtu || "--", { code: true }],
      ["DHCPv6 模式", s.lan.dhcpv6_mode || "--", { code: true }],
      ["Wi-Fi 状态", s.lan.wifi_enabled ? "开启" : "关闭"],
    ]);

    renderLuciTable($("security-status-table"), [
      ["防火墙", s.security.firewall_enable ? "开启" : "关闭"],
      ["NAT 转发", s.security.nat_enable ? "开启" : "关闭"],
      ["UPnP", s.security.upnp_enable ? "开启" : "关闭"],
      ["DMZ", s.security.dmz_enable ? `开启 (${s.security.dmz_ip})` : "关闭"],
      ["端口转发", s.security.portforward_enable ? "开启" : "关闭"],
      ["端口映射", s.security.portmapping_enable ? "开启" : "关闭"],
      ["WAN 远程管理", s.security.remote_web_access_enable ? "开启" : "关闭"],
      ["外网 Ping", s.security.wan_ping_enable ? "允许" : "禁止"],
    ]);

    // System
    renderLuciTable($("sys-hw-table"), [
      ["型号", `${s.device.manufacturer} ${s.device.model_name}`],
      ["硬件 / SoC", `${s.device.hardware_version} / ${s.device.soc_id}`, { code: true }],
      ["Linux 内核", s.device.kernel_version || "--", { code: true }],
      ["固件版本", s.device.firmware_version, { code: true }],
      ["编译时间", s.device.build_date, { code: true }],
      ["IMEI", maskId(s.device.imei), { code: true }],
      ["MAC 地址", s.device.wlan_mac, { code: true }],
      ["传感器温度", `CPU ${s.thermal.cpu_temp}°C / PMU ${s.thermal.pmu_adc}°C / 射频 ${s.thermal.rf_main}°C ${s.thermal.rf_1}°C ${s.thermal.rf_2}°C ${s.thermal.rf_3}°C`, { code: true }],
    ]);

    $("sys-badblocks-badge").textContent = `NAND 坏块: ${s.device.bad_blocks}`;
    renderLuciTable($("sys-disk-table"), (s.device.disks || []).map((d) => [
      d.mount,
      `<div class="cbi-progressbar" title="已用 ${(d.used_kb / 1024).toFixed(1)} MB / 共 ${(d.total_kb / 1024).toFixed(1)} MB (剩余 ${(d.avail_kb / 1024).toFixed(1)} MB, ${d.use_pct}%)"><div style="width:${Math.min(100, d.use_pct)}%"></div></div>`,
      { raw: true },
    ]));

    const dotStatus = (on, text, warnWhenOn) => {
      const cls = on ? (warnWhenOn ? "is-warn" : "is-on") : "";
      return `<span class="svc-status"><span class="svc-dot ${cls}"></span><span>${esc(text)}</span></span>`;
    };
    $("sys-guard-badge").textContent = s.guard.firewall_hook_ok ? "自启保护正常" : "未启用";
    renderLuciTable($("sys-guard-table"), [
      ["SSH 访问", dotStatus(Boolean(s.guard.ztessh_pid), s.guard.ztessh_pid ? "运行中（端口 22）" : "未运行"), { raw: true }],
      ["Web 终端", dotStatus(Boolean(s.guard.ttyd_pid), s.guard.ttyd_pid ? "运行中（端口 7305）" : "未运行"), { raw: true }],
      ["跨升级自启", dotStatus(s.guard.firewall_hook_ok, s.guard.firewall_hook_ok ? "已启用" : "未配置"), { raw: true }],
      ["TR-069 远程管理", dotStatus(s.guard.tr069_enabled, s.guard.tr069_enabled ? "已开启" : "已关闭", true), { raw: true }],
      ["上次固件更新", s.guard.fota_last_time || "--", { code: true }],
    ]);
    $("sys-boot-log").textContent = (s.guard.boot_log && s.guard.boot_log.length) ? s.guard.boot_log.join("\n") : "暂无记录";
    if (state.view === "traffic" || state.view === "overview") loadTraffic();
  }

  function renderDevices() {
    if (!state.snap) return;
    const q = $("device-search").value.trim().toLowerCase();
    const list = (state.snap.lan.clients || []).filter((c) => {
      if (!q) return true;
      return `${c.hostname} ${c.ip_address} ${c.ipv6_address} ${c.mac_address}`.toLowerCase().includes(q);
    });
    $("devices-summary").textContent = `显示 ${list.length} / ${(state.snap.lan.clients || []).length} 台`;
    $("devices-tbody").innerHTML = list.map((c) => `
      <tr class="tr">
        <td class="td">${esc(c.hostname && c.hostname !== "--" ? c.hostname : "未命名")}</td>
        <td class="td code">${esc(c.ip_address)}</td>
        <td class="td code" title="${esc(c.ipv6_address || "")}">${esc(c.ipv6_address || "-")}</td>
        <td class="td code">${esc(c.mac_address)}</td>
        <td class="td">${c.address_source === "Static" ? "静态" : "DHCP"}</td>
        <td class="td num">${fmtDur(c.duration_time)}</td>
        <td class="td num">${c.dhcp_remain_time ? fmtDur(c.dhcp_remain_time) : "永久"}</td>
      </tr>
    `).join("") || `<tr class="tr"><td class="td empty-state" colspan="7">无匹配设备</td></tr>`;
  }
  $("device-search").addEventListener("input", renderDevices);

  // ---------- Traffic Calibration ----------
  function fmtTrafficGB(bytes) {
    if (bytes === null || bytes === undefined || bytes < 0) return "--";
    return fmtBytes(bytes);
  }

  async function loadTraffic() {
    try {
      const res = await fetch("/api/traffic");
      if (res.status === 401) { window.location.replace("/login"); return; }
      if (!res.ok) return;
      const data = await res.json();
      if (data.traffic) renderTraffic(data.traffic);
    } catch (_) {}
  }

  function renderTraffic(t) {
    state.traffic = t;
    const ovBrief = $("ov-month-brief");
    if (ovBrief && t.calibrated && t.effective_remain_bytes >= 0) {
      ovBrief.textContent = t.overage_bytes > 0
        ? `已超出 ${fmtBytes(t.overage_bytes)}`
        : `剩余 ${fmtBytes(t.effective_remain_bytes)} / ${fmtBytes(t.effective_total_bytes)}`;
    }
    const dot = $("traffic-status-dot");
    dot.className = "svc-dot " + (t.calibrated ? "is-on" : (t.cycle_expired ? "is-warn" : ""));
    $("traffic-status-text").textContent = t.status_label || "未校准";
    $("btn-traffic-clear").disabled = !t.anchor;

    if (t.effective_remain_bytes >= 0) {
      $("traffic-hero-label").textContent = t.overage_bytes > 0 ? "当前已超出套餐流量" : "当前估算剩余流量";
      $("traffic-hero-value").textContent = t.overage_bytes > 0 ? `超出 ${fmtBytes(t.overage_bytes)}` : fmtBytes(t.effective_remain_bytes);
    } else {
      $("traffic-hero-label").textContent = "本账期已用流量（尚未设置套餐总量或校准）";
      $("traffic-hero-value").textContent = fmtBytes(t.effective_used_bytes);
    }

    const totalText = t.effective_total_bytes > 0 ? `总量 ${fmtBytes(t.effective_total_bytes)}` : "总量未设定";
    $("traffic-hero-sub").textContent = `账期 ${t.cycle_start} 至 ${t.cycle_end}（已过 ${t.days_elapsed} 天，剩余 ${t.days_remaining} 天）| ${totalText}`;

    const pct = Math.max(0, Math.min(100, Number(t.used_percent) || 0));
    const prog = $("traffic-progress");
    const pctLabel = t.effective_total_bytes > 0
      ? `已用 ${fmtBytes(t.effective_used_bytes)} / ${fmtBytes(t.effective_total_bytes)} (${pct.toFixed(1)}%)`
      : `本机月累计 ${fmtBytes(t.local_month_bytes)}（待校准或填写套餐总量）`;
    prog.setAttribute("title", pctLabel);
    $("traffic-progress-fill").style.width = `${pct.toFixed(1)}%`;

    const estDays = t.est_days_left > 0
      ? (t.est_days_left > 365 ? "超过 1 年" : `约 ${t.est_days_left.toFixed(1)} 天`)
      : (t.overage_bytes > 0 ? "已用完" : "--");

    const anchor = t.anchor;
    const srcMap = { sms: "运营商短信自动校准", manual: "手动对齐校准" };
    const anchorSource = anchor ? (srcMap[anchor.source] || anchor.source) : "暂无校准记录";
    const anchorCutoff = anchor && anchor.sms_cutoff_time ? anchor.sms_cutoff_time : (anchor ? anchor.calibrated_at : "--");
    const anchorBase = anchor
      ? `已用 ${fmtTrafficGB(anchor.official_used_bytes)} / 剩余 ${fmtTrafficGB(anchor.official_remain_bytes)}`
      : "--";
    const dirRow = anchor && anchor.dir_total_bytes > 0
      ? `<div class="iface-row"><span class="iface-label">定向流量（运营商参考）</span><span class="iface-val num">已用 ${fmtBytes(anchor.dir_used_bytes)} / 共 ${fmtBytes(anchor.dir_total_bytes)}（剩 ${fmtBytes(anchor.dir_remain_bytes)}）</span></div>`
      : "";

    $("traffic-summary-boxes").innerHTML = `
      <div class="ifacebox">
        <div class="ifacebox-head active"><strong>套餐与消耗估算</strong></div>
        <div class="ifacebox-body">
          <div class="iface-row"><span class="iface-label">月套餐总量</span><span class="iface-val num">${t.effective_total_bytes > 0 ? fmtBytes(t.effective_total_bytes) : "未设定"}</span></div>
          <div class="iface-row"><span class="iface-label">当前估算已用</span><span class="iface-val num">${fmtBytes(t.effective_used_bytes)}</span></div>
          <div class="iface-row"><span class="iface-label">当前估算剩余</span><span class="iface-val num">${t.effective_remain_bytes >= 0 ? fmtBytes(t.effective_remain_bytes) : "--"}</span></div>
          <div class="iface-row"><span class="iface-label">日均消耗</span><span class="iface-val num">${t.daily_avg_bytes > 0 ? fmtBytes(t.daily_avg_bytes) + " / 天" : "--"}</span></div>
          <div class="iface-row"><span class="iface-label">预计可用</span><span class="iface-val num">${estDays}</span></div>
          ${dirRow}
        </div>
      </div>
      <div class="ifacebox">
        <div class="ifacebox-head"><strong>校准锚点与本机计数器</strong></div>
        <div class="ifacebox-body">
          <div class="iface-row"><span class="iface-label">校准来源</span><span class="iface-val">${esc(anchorSource)}</span></div>
          <div class="iface-row"><span class="iface-label">运营商截止时间</span><span class="iface-val code">${esc(anchorCutoff)}</span></div>
          <div class="iface-row"><span class="iface-label">校准时官方基准</span><span class="iface-val num">${anchorBase}</span></div>
          <div class="iface-row"><span class="iface-label">校准后本机新增</span><span class="iface-val num">${t.calibrated ? fmtBytes(t.delta_since_calib_bytes) : "--"}</span></div>
          <div class="iface-row"><span class="iface-label">今日 / 历史总计数</span><span class="iface-val num">${fmtBytes(t.local_day_bytes)} / ${fmtBytes(t.local_total_bytes)}</span></div>
        </div>
      </div>
    `;

    $("traffic-carrier-info").textContent = `${t.carrier_name || "--"}（推荐 ${t.preset.query_number} 发送 ${t.preset.query_cmd}）`;

    if (!state.trafficFormsHydrated) {
      $("inp-tf-number").value = t.query_number || t.preset.query_number || "";
      $("inp-tf-cmd").value = t.query_cmd || t.preset.query_cmd || "";
      $("inp-tf-billday").value = t.billing_day || 1;
      $("inp-tf-plan").value = t.plan_total_bytes > 0 ? (t.plan_total_bytes / (1024 ** 3)).toFixed(2).replace(/\.00$/, "") : "";
      state.trafficFormsHydrated = true;
    }

    renderCarrierPresets(t.all_presets || [], $("inp-tf-number").value.trim() || t.preset.query_number);
  }

  function renderCarrierPresets(presets, activeNumber) {
    const box = $("tf-carrier-presets");
    const chipsBox = $("tf-cmd-chips");
    const noteEl = $("tf-preset-note");
    if (!box || !presets.length) return;

    const current = presets.find((p) => p.query_number === activeNumber) || presets[0];
    box.innerHTML = presets.map((p) => {
      const isAct = p.query_number === current.query_number;
      return `<button type="button" class="cbi-button ${isAct ? "cbi-button-apply" : ""}" data-preset-id="${esc(p.id)}">${esc(p.carrier_name)} (${esc(p.query_number)})</button>`;
    }).join("");

    noteEl.textContent = current.note || "";
    const curCmd = $("inp-tf-cmd").value.trim().toUpperCase();
    chipsBox.innerHTML = (current.fallback_cmds || []).map((c) => {
      const active = curCmd === c.toUpperCase();
      return `<button type="button" class="cbi-button ${active ? "cbi-button-apply" : ""}" data-cmd-chip="${esc(c)}">${esc(c)}</button>`;
    }).join("");

    box.querySelectorAll("[data-preset-id]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const picked = presets.find((p) => p.id === btn.dataset.presetId);
        if (!picked) return;
        $("inp-tf-number").value = picked.query_number;
        $("inp-tf-cmd").value = picked.query_cmd;
        renderCarrierPresets(presets, picked.query_number);
        showToast(`已切换至 ${picked.carrier_name} 策略（${picked.query_number} / ${picked.query_cmd}）`);
      });
    });

    chipsBox.querySelectorAll("[data-cmd-chip]").forEach((btn) => {
      btn.addEventListener("click", () => {
        $("inp-tf-cmd").value = btn.dataset.cmdChip;
        renderCarrierPresets(presets, $("inp-tf-number").value.trim() || current.query_number);
      });
    });
  }

  async function scanTrafficSMS(force) {
    $("tf-sms-tbody").innerHTML = `<tr class="tr"><td class="td empty-state" colspan="8">正在扫描收件箱...</td></tr>`;
    try {
      const res = await fetch(`/api/traffic/scan-sms${force ? "?refresh=1" : ""}`);
      if (res.status === 401) { window.location.replace("/login"); return; }
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "扫描失败");
      state.trafficSmsRecords = data.records || [];
      state.trafficSmsLoaded = true;
      renderTrafficSMS();
    } catch (err) {
      $("tf-sms-tbody").innerHTML = `<tr class="tr"><td class="td empty-state" colspan="8">识别失败: ${esc(err.message)}</td></tr>`;
    }
  }

  function renderTrafficSMS() {
    const list = state.trafficSmsRecords || [];
    const genCount = list.filter((r) => r.category === "general").length;
    $("tf-sms-count").textContent = `共识别 ${list.length} 条（其中通用流量 ${genCount} 条）`;
    $("tf-sms-tbody").innerHTML = list.map((r) => {
      const isDir = r.category === "directional";
      const badge = isDir
        ? `<span class="tf-cat-badge is-dir">定向</span>`
        : `<span class="tf-cat-badge is-gen">通用</span>`;
      return `<tr class="tr">
        <td class="td code">${esc(r.number)}</td>
        <td class="td">${badge}</td>
        <td class="td code">${esc(r.cutoff_time || "--")}</td>
        <td class="td num">${fmtTrafficGB(r.total_bytes)}</td>
        <td class="td num">${fmtTrafficGB(r.used_bytes)}</td>
        <td class="td num">${r.exhausted ? "0 B（已用完）" : fmtTrafficGB(r.remain_bytes)}</td>
        <td class="td code">${esc(r.date || "--")}</td>
        <td class="td right">
          <button type="button" class="cbi-button ${isDir ? "" : "cbi-button-apply"}" data-apply-tfsms="${r.sms_id}" ${isDir ? 'title="定向流量不建议用于校准通用流量主套餐"' : ""}>以此校准</button>
        </td>
      </tr>`;
    }).join("") || `<tr class="tr"><td class="td empty-state" colspan="8">收件箱暂未发现可解析的运营商流量短信</td></tr>`;

    $("tf-sms-tbody").querySelectorAll("[data-apply-tfsms]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const id = Number(btn.dataset.applyTfsms);
        try {
          const res = await fetch("/api/traffic/apply-sms", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ sms_id: id }),
          });
          if (res.status === 401) { window.location.replace("/login"); return; }
          const data = await res.json();
          if (!res.ok || !data.ok) { showToast(data.error || "对齐失败"); return; }
          renderTraffic(data.traffic);
          showToast("已按该条短信对齐锚点，本机增量归零");
        } catch (err) {
          showToast("请求失败: " + err.message);
        }
      });
    });
  }

  async function requestTrafficSMSCalib() {
    const number = $("inp-tf-number").value.trim() || (state.traffic && state.traffic.query_number) || "10001";
    const command = $("inp-tf-cmd").value.trim() || (state.traffic && state.traffic.query_cmd) || "108";
    try {
      const res = await fetch("/api/traffic/calibrate-sms", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ number, command, confirmed: false }),
      });
      if (res.status === 401) { window.location.replace("/login"); return; }
      const data = await res.json();
      if (!res.ok) { showToast(data.error || "参数无效"); return; }
      openActionDialog({
        action: "traffic_sms_calib",
        customEndpoint: "/api/traffic/calibrate-sms",
        customPayload: { number, command },
        data,
        title: data.readonly_locked ? "发送流量查询短信预览（只读模式）" : "确认发送流量查询短信",
        summary: data.summary || "",
        command: data.command || "",
        confirmLabel: data.readonly_locked ? "校验命令" : "发送并等待回复",
        runningLabel: "等待回复中...",
      });
    } catch (err) {
      showToast("请求失败: " + err.message);
    }
  }

  $("btn-traffic-sms-calib").addEventListener("click", requestTrafficSMSCalib);
  $("btn-tf-send").addEventListener("click", requestTrafficSMSCalib);
  $("btn-traffic-scan").addEventListener("click", () => { scanTrafficSMS(true); showToast("已重新扫描收件箱"); });
  $("btn-tf-rescan").addEventListener("click", () => { scanTrafficSMS(true); showToast("已重新扫描收件箱"); });

  $("btn-tf-save").addEventListener("click", async () => {
    const planRaw = $("inp-tf-plan").value.trim();
    const body = {
      query_number: $("inp-tf-number").value.trim(),
      query_cmd: $("inp-tf-cmd").value.trim(),
      billing_day: Number($("inp-tf-billday").value) || 1,
      plan_total_gb: planRaw ? Number(planRaw) : 0,
    };
    try {
      const res = await fetch("/api/traffic/settings", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
      if (res.status === 401) { window.location.replace("/login"); return; }
      const data = await res.json();
      if (!res.ok || !data.ok) { showToast(data.error || "保存失败"); return; }
      renderTraffic(data.traffic);
      showToast("校准设置已保存");
    } catch (err) {
      showToast("保存失败: " + err.message);
    }
  });

  $("btn-traffic-clear").addEventListener("click", async () => {
    try {
      const res = await fetch("/api/traffic/clear", { method: "POST" });
      if (res.status === 401) { window.location.replace("/login"); return; }
      const data = await res.json();
      if (data.traffic) renderTraffic(data.traffic);
      showToast("已清除当前卡的校准基准");
    } catch (err) {
      showToast("清除失败: " + err.message);
    }
  });

  $("btn-tf-manual").addEventListener("click", async () => {
    const remStr = $("inp-tf-man-remain").value.trim();
    const usedStr = $("inp-tf-man-used").value.trim();
    const totalStr = $("inp-tf-man-total").value.trim();
    if (!remStr && !usedStr) { showToast("请填写官方剩余流量或已用流量"); return; }
    try {
      const res = await fetch("/api/traffic/manual", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          total_gb: totalStr ? Number(totalStr) : 0,
          remain_gb: remStr ? Number(remStr) : 0,
          used_gb: usedStr ? Number(usedStr) : 0,
          has_remain: remStr !== "",
          has_used: usedStr !== "",
        }),
      });
      if (res.status === 401) { window.location.replace("/login"); return; }
      const data = await res.json();
      if (!res.ok || !data.ok) { showToast(data.error || "校准失败"); return; }
      renderTraffic(data.traffic);
      showToast("手动对齐完成，本机增量已归零");
    } catch (err) {
      showToast("请求失败: " + err.message);
    }
  });

  $("btn-tf-parse-test").addEventListener("click", async () => {
    const content = $("inp-tf-test-sms").value.trim();
    if (!content) { showToast("请先粘贴短信文本"); return; }
    try {
      const res = await fetch("/api/traffic/parse-test", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ number: $("inp-tf-number").value.trim() || "10001", content }),
      });
      if (res.status === 401) { window.location.replace("/login"); return; }
      const data = await res.json();
      if (!data.matched) {
        $("tf-test-result").textContent = "未能从该文本识别出有效流量数据";
        $("btn-tf-apply-test").disabled = true;
        return;
      }
      const p = data.parsed;
      const cat = p.category === "directional" ? "定向流量" : "通用流量";
      $("tf-test-result").textContent = `识别成功：${cat} | 截止 ${p.cutoff_time || "--"} | 总量 ${fmtTrafficGB(p.total_bytes)} | 已用 ${fmtTrafficGB(p.used_bytes)} | 剩余 ${fmtTrafficGB(p.remain_bytes)}`;
      $("btn-tf-apply-test").disabled = false;
    } catch (err) {
      showToast("解析失败: " + err.message);
    }
  });

  $("btn-tf-apply-test").addEventListener("click", async () => {
    const raw_text = $("inp-tf-test-sms").value.trim();
    if (!raw_text) return;
    try {
      const res = await fetch("/api/traffic/apply-sms", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ number: $("inp-tf-number").value.trim() || "10001", raw_text }),
      });
      if (res.status === 401) { window.location.replace("/login"); return; }
      const data = await res.json();
      if (!res.ok || !data.ok) { showToast(data.error || "对齐失败"); return; }
      renderTraffic(data.traffic);
      showToast("已按测试短信完成锚点对齐");
    } catch (err) {
      showToast("请求失败: " + err.message);
    }
  });

  // ---------- SMS Conversation Bubbles & Batch Manager ----------
  const KNOWN_SMS_CONTACTS = {
    "10001": "中国电信",
    "10000": "中国电信客服",
    "10010": "中国联通",
    "10016": "中国联通客服",
    "10086": "中国移动",
    "10099": "中国广电",
  };

  function isSentSMS(m) {
    return m.direction === "out" || m.tag === "2" || m.tag === "3";
  }

  function smsCarrierTag(num) {
    return KNOWN_SMS_CONTACTS[String(num || "").trim()] || "";
  }

  function shortThreadTime(dateStr) {
    if (!dateStr) return "";
    const parts = dateStr.split(" ");
    if (parts.length < 2) return dateStr;
    const today = new Date().toISOString().slice(0, 10);
    if (parts[0] === today) return parts[1].slice(0, 5);
    return parts[0].slice(5);
  }

  function buildSMSThreads() {
    const map = new Map();
    for (const m of state.sms) {
      const num = (m.number || "未知号码").trim();
      let th = map.get(num);
      if (!th) {
        th = {
          number: num,
          carrier: smsCarrierTag(num),
          messages: [],
          unreadCount: 0,
          hasOTP: false,
          latestID: -1,
          latestMsg: null,
        };
        map.set(num, th);
      }
      th.messages.push(m);
      if (!isSentSMS(m) && m.unread) th.unreadCount++;
      if (!isSentSMS(m) && m.otp_code) th.hasOTP = true;
      if (m.id > th.latestID) {
        th.latestID = m.id;
        th.latestMsg = m;
      }
    }
    const threads = [...map.values()];
    for (const th of threads) {
      // Chronological ascending inside chat pane (oldest at top, newest at bottom)
      th.messages.sort((a, b) => a.id - b.id);
    }
    threads.sort((a, b) => b.latestID - a.latestID);
    return threads;
  }

  async function autoMarkThreadRead(th) {
    if (!th || th.unreadCount <= 0) return;
    if (!state.snap || state.snap.read_only) return;
    const unreadIDs = th.messages
      .filter((m) => !isSentSMS(m) && m.unread && !state.smsAutoReadTried.has(m.id))
      .map((m) => m.id);
    if (!unreadIDs.length) return;
    unreadIDs.forEach((id) => state.smsAutoReadTried.add(id));

    // Optimistically update local UI immediately so it feels instant
    for (const m of th.messages) {
      if (unreadIDs.includes(m.id)) m.unread = false;
    }
    renderSMS(false);

    try {
      const res = await fetch("/api/action", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action: "sms_mark_all_read", params: { ids: unreadIDs.join(",") }, confirmed: true }),
      });
      if (res.status === 401) { redirectToLogin(); return; }
      fetchSnapshot(true);
    } catch (_) {}
  }

  async function loadSMS(force) {
    if (state.smsLoading) return;
    state.smsLoading = true;
    const refreshBtn = $("btn-refresh-sms");
    if (refreshBtn) {
      refreshBtn.disabled = true;
      refreshBtn.textContent = "刷新中...";
    }
    if (!state.smsLoaded) {
      $("sms-thread-list").innerHTML = `<div class="empty-state">正在读取短信...</div>`;
    }
    const ctrl = new AbortController();
    const timer = setTimeout(() => ctrl.abort(), 22000);
    try {
      const res = await fetch(`/api/sms${force ? "?refresh=1" : ""}`, { signal: ctrl.signal });
      if (res.status === 401) { redirectToLogin(); return; }
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "读取失败");
      const wasLoaded = state.smsLoaded;
      state.sms = data.messages || [];
      state.smsLoaded = true;
      renderSMS(!wasLoaded || force);
      if (force) showToast("短信已刷新");
    } catch (err) {
      const msg = err.name === "AbortError" ? "读取超时，请重试" : err.message;
      if (!state.smsLoaded) {
        $("sms-thread-list").innerHTML = `<div class="empty-state">读取失败: ${esc(msg)}</div>`;
      } else {
        showToast("刷新失败: " + msg);
      }
    } finally {
      clearTimeout(timer);
      state.smsLoading = false;
      if (refreshBtn) {
        refreshBtn.disabled = false;
        refreshBtn.textContent = "刷新";
      }
    }
  }

  function renderSMS(scrollChatBottom = false) {
    const q = $("sms-search").value.trim().toLowerCase();
    const allThreads = buildSMSThreads();
    const unreadTotal = state.sms.filter((m) => !isSentSMS(m) && m.unread).length;

    $("sms-cnt-all").textContent = allThreads.length ? `(${allThreads.length})` : "";
    $("sms-cnt-unread").textContent = unreadTotal ? `(${unreadTotal})` : "";
    $("btn-sms-mark-all").disabled = unreadTotal === 0;
    $("btn-sms-batch-threads").classList.toggle("cbi-button-apply", state.smsBatchThreads);
    $("btn-sms-batch-threads").textContent = state.smsBatchThreads ? "退出批量" : "批量管理";

    const filteredThreads = allThreads.filter((th) => {
      if (state.smsFilter === "unread" && th.unreadCount === 0) return false;
      if (state.smsFilter === "otp" && !th.hasOTP) return false;
      if (q) {
        const hit = `${th.number} ${th.carrier}`.toLowerCase().includes(q)
          || th.messages.some((m) => m.content.toLowerCase().includes(q));
        if (!hit) return false;
      }
      return true;
    });

    // Ensure active thread stays valid on desktop
    const isNarrow = window.matchMedia("(max-width: 820px)").matches;
    if (state.smsActiveNumber && !allThreads.some((t) => t.number === state.smsActiveNumber)) {
      state.smsActiveNumber = "";
      $("sms-workspace").classList.remove("is-mobile-chat");
    }
    if (!state.smsActiveNumber && !isNarrow && filteredThreads.length > 0) {
      state.smsActiveNumber = filteredThreads[0].number;
    }

    // Render left thread list
    $("sms-thread-list").innerHTML = filteredThreads.map((th) => {
      const active = th.number === state.smsActiveNumber;
      const checked = state.smsSelectedThreads.has(th.number);
      const latest = th.latestMsg;
      const previewPrefix = latest && isSentSMS(latest) ? "我: " : "";
      const preview = latest ? `${previewPrefix}${latest.content.replace(/\s+/g, " ")}` : "";
      return `
        <div class="sms-thread-item ${active ? "is-active" : ""}" data-thread-num="${esc(th.number)}">
          ${state.smsBatchThreads ? `<input type="checkbox" class="sms-thread-check" data-th-chk="${esc(th.number)}" ${checked ? "checked" : ""}>` : ""}
          <div class="sms-thread-main">
            <div class="sms-thread-top">
              <div class="sms-thread-name code">${esc(th.number)}${th.carrier ? `<span class="sms-thread-carrier">${esc(th.carrier)}</span>` : ""}</div>
              <span class="sms-thread-time num">${esc(shortThreadTime(latest ? latest.date : ""))}</span>
            </div>
            <div class="sms-thread-bottom">
              <div class="sms-thread-preview">${esc(preview)}</div>
              ${th.unreadCount > 0 ? `<span class="sms-thread-badge num">${th.unreadCount}</span>` : ""}
            </div>
          </div>
        </div>
      `;
    }).join("") || `<div class="empty-state">暂无匹配会话</div>`;

    // Bind thread clicks & checkboxes
    $("sms-thread-list").querySelectorAll("[data-thread-num]").forEach((row) => {
      row.addEventListener("click", (e) => {
        const num = row.dataset.threadNum;
        if (state.smsBatchThreads) {
          if (e.target.tagName !== "INPUT") {
            if (state.smsSelectedThreads.has(num)) state.smsSelectedThreads.delete(num);
            else state.smsSelectedThreads.add(num);
            renderSMS(false);
          }
          return;
        }
        const changed = state.smsActiveNumber !== num;
        state.smsActiveNumber = num;
        state.smsBatchMsgs = false;
        state.smsSelectedMsgs.clear();
        if (window.matchMedia("(max-width: 820px)").matches) {
          $("sms-workspace").classList.add("is-mobile-chat");
        }
        renderSMS(changed || true);
        const picked = allThreads.find((t) => t.number === num);
        if (picked && picked.unreadCount > 0) {
          autoMarkThreadRead(picked);
        }
      });
    });
    $("sms-thread-list").querySelectorAll("[data-th-chk]").forEach((chk) => {
      chk.addEventListener("change", () => {
        const num = chk.dataset.thChk;
        if (chk.checked) state.smsSelectedThreads.add(num);
        else state.smsSelectedThreads.delete(num);
        updateThreadBatchBar(filteredThreads);
      });
    });

    updateThreadBatchBar(filteredThreads);

    // Render right chat bubble pane
    const activeThread = allThreads.find((t) => t.number === state.smsActiveNumber);
    renderSMSChat(activeThread, scrollChatBottom);
  }

  function updateThreadBatchBar(visibleThreads) {
    const bar = $("sms-thread-batch-bar");
    bar.hidden = !state.smsBatchThreads;
    if (!state.smsBatchThreads) return;
    const count = state.smsSelectedThreads.size;
    $("sms-th-selected-info").textContent = `已选 ${count} 个会话`;
    $("btn-th-delete").disabled = count === 0;
    $("btn-th-mark-read").disabled = count === 0;
    const allSelected = visibleThreads.length > 0 && visibleThreads.every((t) => state.smsSelectedThreads.has(t.number));
    $("btn-th-select-all").textContent = allSelected ? "取消全选" : "全选";
  }

  function renderSMSChat(th, scrollBottom) {
    const head = $("sms-chat-head");
    const body = $("sms-chat-body");
    const msgBar = $("sms-msg-batch-bar");
    const composer = $("sms-composer");

    if (!th) {
      head.hidden = true;
      msgBar.hidden = true;
      composer.hidden = true;
      body.innerHTML = `<div class="empty-state">请从左侧选择一个号码查看对话</div>`;
      return;
    }

    head.hidden = false;
    composer.hidden = state.smsBatchMsgs;
    $("sms-chat-title").textContent = th.carrier ? `${th.number}（${th.carrier}）` : th.number;
    $("sms-chat-sub").textContent = `共 ${th.messages.length} 条短信`;
    $("btn-sms-batch-msgs").classList.toggle("cbi-button-apply", state.smsBatchMsgs);
    $("btn-sms-batch-msgs").textContent = state.smsBatchMsgs ? "退出多选" : "多选消息";

    // Filter messages inside OTP mode only if OTP tab is active and user wants OTPs, or show full conversation context
    let lastDay = "";
    const htmlParts = [];
    for (const m of th.messages) {
      const sent = isSentSMS(m);
      const day = (m.date || "").split(" ")[0] || "";
      if (day && day !== lastDay) {
        htmlParts.push(`<div class="sms-date-sep num">${esc(day)}</div>`);
        lastDay = day;
      }
      const timeOnly = (m.date || "").split(" ")[1] || m.date || "";
      const selected = state.smsSelectedMsgs.has(m.id);
      const rowCls = [
        "sms-msg-row",
        sent ? "is-out" : "is-in",
        !sent && m.unread ? "is-unread" : "",
        m.tag === "3" ? "is-fail" : "",
        selected ? "is-selected" : "",
      ].filter(Boolean).join(" ");

      const otpBlock = (!sent && m.otp_code)
        ? `<div class="sms-bubble-otp"><span class="section-note code">验证码 ${esc(m.otp_code)}</span><button type="button" class="cbi-button cbi-button-apply" data-copy-otp="${esc(m.otp_code)}" title="验证码 ${esc(m.otp_code)}">复制验证码</button></div>`
        : "";

      const metaActions = state.smsBatchMsgs ? "" : (
        sent
          ? `<button type="button" class="sms-meta-btn is-danger" data-del-sms="${m.id}">删除</button>`
          : `${m.unread
              ? `<button type="button" class="sms-meta-btn" data-mark-read="${m.id}">标为已读</button>`
              : `<button type="button" class="sms-meta-btn" data-mark-unread="${m.id}">标为未读</button>`}
             <button type="button" class="sms-meta-btn is-danger" data-del-sms="${m.id}">删除</button>`
      );

      htmlParts.push(`
        <div class="${rowCls}" data-msg-id="${m.id}">
          ${state.smsBatchMsgs ? `<input type="checkbox" class="sms-msg-check" data-msg-chk="${m.id}" ${selected ? "checked" : ""}>` : ""}
          <div class="sms-bubble-col">
            <div class="sms-bubble">${esc(m.content)}${otpBlock}</div>
            <div class="sms-bubble-meta num">
              <span>${esc(timeOnly)}</span>
              ${m.tag === "3" ? '<span class="sms-tag is-fail">发送失败</span>' : ""}
              ${!sent && m.unread ? '<span class="sms-tag">未读</span>' : ""}
              ${metaActions}
            </div>
          </div>
        </div>
      `);
    }

    body.innerHTML = htmlParts.join("") || `<div class="empty-state">该会话暂无短信</div>`;

    if (scrollBottom) {
      body.scrollTop = body.scrollHeight;
      requestAnimationFrame(() => {
        body.scrollTop = body.scrollHeight;
      });
    }

    // Bind bubble actions
    body.querySelectorAll("[data-copy-otp]").forEach((btn) => {
      btn.addEventListener("click", (e) => { e.stopPropagation(); copyText(btn.dataset.copyOtp, `验证码 ${btn.dataset.copyOtp}`); });
    });
    body.querySelectorAll("[data-mark-read]").forEach((btn) => {
      btn.addEventListener("click", () => quickSMSAction("sms_mark_read", { id: btn.dataset.markRead }, "已标为已读"));
    });
    body.querySelectorAll("[data-mark-unread]").forEach((btn) => {
      btn.addEventListener("click", () => quickSMSAction("sms_mark_unread", { id: btn.dataset.markUnread }, "已标为未读"));
    });
    body.querySelectorAll("[data-del-sms]").forEach((btn) => {
      btn.addEventListener("click", () => requestActionPreview("sms_delete", { id: btn.dataset.delSms }));
    });
    if (state.smsBatchMsgs) {
      body.querySelectorAll("[data-msg-id]").forEach((row) => {
        row.addEventListener("click", (e) => {
          if (e.target.tagName === "INPUT" || e.target.tagName === "BUTTON") return;
          const id = Number(row.dataset.msgId);
          if (state.smsSelectedMsgs.has(id)) state.smsSelectedMsgs.delete(id);
          else state.smsSelectedMsgs.add(id);
          renderSMSChat(th, false);
        });
      });
      body.querySelectorAll("[data-msg-chk]").forEach((chk) => {
        chk.addEventListener("change", () => {
          const id = Number(chk.dataset.msgChk);
          if (chk.checked) state.smsSelectedMsgs.add(id);
          else state.smsSelectedMsgs.delete(id);
          updateMsgBatchBar(th);
        });
      });
    }
    updateMsgBatchBar(th);
  }

  function updateMsgBatchBar(th) {
    const bar = $("sms-msg-batch-bar");
    bar.hidden = !state.smsBatchMsgs || !th;
    if (!state.smsBatchMsgs || !th) return;
    const count = state.smsSelectedMsgs.size;
    $("sms-msg-selected-info").textContent = `已选 ${count} 条`;
    $("btn-msg-delete").disabled = count === 0;
    const allSel = th.messages.length > 0 && th.messages.every((m) => state.smsSelectedMsgs.has(m.id));
    $("btn-msg-select-all").textContent = allSel ? "取消全选" : "全选";
  }

  async function quickSMSAction(action, params, okMsg) {
    if (!state.snap || state.snap.read_only) {
      return requestActionPreview(action, params);
    }
    try {
      const res = await fetch("/api/action", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action, params, confirmed: true }),
      });
      if (res.status === 401) { redirectToLogin(); return; }
      const data = await res.json();
      if (!res.ok || !data.ok) {
        showToast(data.message || data.error || "操作失败");
        return;
      }
      showToast(okMsg);
      await loadSMS(true);
      fetchSnapshot(true);
    } catch (err) {
      showToast("通信错误: " + err.message);
    }
  }

  document.querySelectorAll("#sms-tabs a[data-sms-filter]").forEach((a) => {
    a.addEventListener("click", (e) => {
      e.preventDefault();
      state.smsFilter = a.dataset.smsFilter;
      document.querySelectorAll("#sms-tabs li").forEach((li) => li.classList.toggle("active", li.contains(a)));
      renderSMS(false);
    });
  });
  $("sms-search").addEventListener("input", () => renderSMS(false));
  $("btn-refresh-sms").addEventListener("click", () => loadSMS(true));
  $("btn-sms-mark-all").addEventListener("click", () => {
    const ids = state.sms.filter((m) => !isSentSMS(m) && m.unread).map((m) => m.id).join(",");
    if (!ids) { showToast("当前没有未读短信"); return; }
    quickSMSAction("sms_mark_all_read", { ids }, "已全部标为已读");
  });
  $("btn-sms-batch-threads").addEventListener("click", () => {
    state.smsBatchThreads = !state.smsBatchThreads;
    if (!state.smsBatchThreads) state.smsSelectedThreads.clear();
    renderSMS(false);
  });
  $("btn-th-select-all").addEventListener("click", () => {
    const all = buildSMSThreads();
    const visible = all.filter((th) => {
      if (state.smsFilter === "unread" && th.unreadCount === 0) return false;
      if (state.smsFilter === "otp" && !th.hasOTP) return false;
      return true;
    });
    const allSelected = visible.length > 0 && visible.every((t) => state.smsSelectedThreads.has(t.number));
    if (allSelected) state.smsSelectedThreads.clear();
    else visible.forEach((t) => state.smsSelectedThreads.add(t.number));
    renderSMS(false);
  });
  $("btn-th-mark-read").addEventListener("click", () => {
    const ids = state.sms
      .filter((m) => state.smsSelectedThreads.has((m.number || "未知号码").trim()) && !isSentSMS(m) && m.unread)
      .map((m) => m.id)
      .join(",");
    if (!ids) { showToast("所选会话没有未读短信"); return; }
    quickSMSAction("sms_mark_all_read", { ids }, "所选会话已标为已读");
  });
  $("btn-th-delete").addEventListener("click", () => {
    const ids = state.sms
      .filter((m) => state.smsSelectedThreads.has((m.number || "未知号码").trim()))
      .map((m) => m.id)
      .join(",");
    if (!ids) { showToast("请先勾选要删除的会话"); return; }
    requestActionPreview("sms_batch_delete", { ids });
  });

  $("btn-sms-back").addEventListener("click", () => {
    $("sms-workspace").classList.remove("is-mobile-chat");
  });
  $("btn-sms-batch-msgs").addEventListener("click", () => {
    state.smsBatchMsgs = !state.smsBatchMsgs;
    if (!state.smsBatchMsgs) state.smsSelectedMsgs.clear();
    renderSMS(false);
  });
  $("btn-sms-del-thread").addEventListener("click", () => {
    const ids = state.sms
      .filter((m) => (m.number || "未知号码").trim() === state.smsActiveNumber)
      .map((m) => m.id)
      .join(",");
    if (!ids) return;
    requestActionPreview("sms_batch_delete", { ids });
  });
  $("btn-msg-select-all").addEventListener("click", () => {
    const th = buildSMSThreads().find((t) => t.number === state.smsActiveNumber);
    if (!th) return;
    const allSel = th.messages.length > 0 && th.messages.every((m) => state.smsSelectedMsgs.has(m.id));
    if (allSel) state.smsSelectedMsgs.clear();
    else th.messages.forEach((m) => state.smsSelectedMsgs.add(m.id));
    renderSMSChat(th, false);
  });
  $("btn-msg-select-dup").addEventListener("click", () => {
    const th = buildSMSThreads().find((t) => t.number === state.smsActiveNumber);
    if (!th) return;
    state.smsSelectedMsgs.clear();
    // Walk newest -> oldest; keep the newest copy of each identical normalized text, select older duplicates
    const seen = new Set();
    let dupCount = 0;
    for (let i = th.messages.length - 1; i >= 0; i--) {
      const m = th.messages[i];
      const norm = `${isSentSMS(m) ? "out" : "in"}|${m.content.trim().slice(0, 120)}`;
      if (seen.has(norm)) {
        state.smsSelectedMsgs.add(m.id);
        dupCount++;
      } else {
        seen.add(norm);
      }
    }
    renderSMSChat(th, false);
    showToast(dupCount > 0 ? `已勾选 ${dupCount} 条重复短信（保留最新 1 条）` : "当前会话没有发现重复短信");
  });
  $("btn-msg-delete").addEventListener("click", () => {
    const ids = [...state.smsSelectedMsgs].join(",");
    if (!ids) { showToast("请先勾选要删除的短信"); return; }
    requestActionPreview("sms_batch_delete", { ids });
  });

  $("inp-sms-quick").addEventListener("input", () => {
    $("sms-quick-count").textContent = `${[...$("inp-sms-quick").value].length} 字`;
  });
  $("inp-sms-quick").addEventListener("keydown", (e) => {
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      e.preventDefault();
      $("btn-sms-quick-send").click();
    }
  });
  $("btn-sms-quick-send").addEventListener("click", () => {
    const num = state.smsActiveNumber;
    const body = $("inp-sms-quick").value.trim();
    if (!num) { showToast("请先选择会话"); return; }
    if (!body) { showToast("请输入回复内容"); return; }
    requestActionPreview("sms_send", { number: num, body });
  });
  $("btn-send-sms").addEventListener("click", () => {
    composeDialog.close();
    requestActionPreview("sms_send", { number: $("inp-sms-to").value, body: $("inp-sms-body").value });
  });

  // ---------- Action Bindings ----------
  $("btn-apply-netselect").addEventListener("click", () => requestActionPreview("net_select", { net_select: $("sel-net-select").value }));
  $("btn-nbr-refresh").addEventListener("click", async () => {
    const btn = $("btn-nbr-refresh");
    btn.disabled = true;
    btn.textContent = "刷新中...";
    try {
      await fetchSnapshot(true);
      showToast("邻区列表已刷新（未中断上网）");
    } finally {
      btn.disabled = false;
      btn.textContent = "刷新邻区";
    }
  });
  $("btn-nbr-deep-scan").addEventListener("click", async () => {
    try {
      const res = await fetch("/api/cellular/scan-neighbors", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ confirmed: false }),
      });
      if (res.status === 401) { redirectToLogin(); return; }
      const data = await res.json();
      if (!res.ok) { showToast(data.error || "请求失败"); return; }
      openActionDialog({
        action: "scan_neighbors",
        customEndpoint: "/api/cellular/scan-neighbors",
        customPayload: {},
        data,
        title: data.readonly_locked ? "深度全频扫描预览（只读模式）" : "确认 5G 深度全频扫描（会断网）",
        summary: data.summary || "",
        command: data.command || "",
        confirmLabel: data.readonly_locked ? "校验命令" : "确认断网并扫描",
        runningLabel: "扫描中...",
      });
    } catch (err) {
      showToast("请求失败: " + err.message);
    }
  });
  $("btn-apply-antenna").addEventListener("click", () => requestActionPreview("antenna_mode", { state: $("sel-antenna").value }));
  $("btn-apply-sim").addEventListener("click", () => requestActionPreview("sim_slot", { slot: $("sel-sim-slot").value }));
  $("btn-apply-dns").addEventListener("click", () => requestActionPreview("wan_dns", { mode: $("sel-dns-mode").value, dns1: $("inp-dns1").value, dns2: $("inp-dns2").value }));
  $("btn-apply-bands").addEventListener("click", () => {
    const bands = [...document.querySelectorAll("#sa-band-chips input:checked")].map((i) => i.value).join(",");
    requestActionPreview("sa_band_lock", { bands });
  });
  $("btn-apply-celllock").addEventListener("click", () => requestActionPreview("nr_cell_lock", {
    band: $("inp-lock-band").value, pci: $("inp-lock-pci").value, arfcn: $("inp-lock-arfcn").value,
  }));
  $("btn-reset-rf").addEventListener("click", () => requestActionPreview("reset_band_cell", {}));
  $("btn-upnp-on").addEventListener("click", () => requestActionPreview("upnp_toggle", { enable: "1" }));
  $("btn-upnp-off").addEventListener("click", () => requestActionPreview("upnp_toggle", { enable: "0" }));
  $("btn-dmz-enable").addEventListener("click", () => requestActionPreview("dmz_config", { enable: "1", ip: $("inp-dmz-ip").value }));
  $("btn-dmz-disable").addEventListener("click", () => requestActionPreview("dmz_config", { enable: "0", ip: "" }));
  $("btn-settings-reboot").addEventListener("click", () => requestActionPreview("reboot", {}));

  // ---------- Terminal & Password Management ----------
  const termReloadBtn = $("btn-term-reload");
  if (termReloadBtn) {
    termReloadBtn.addEventListener("click", () => {
      const frame = $("terminal-frame");
      if (frame) {
        frame.setAttribute("src", `/terminal/?t=${Date.now()}`);
        showToast("正在重新连接终端...");
      }
    });
  }

  async function loadAuthInfo() {
    try {
      const res = await fetch("/api/auth/info");
      if (res.status === 401) { redirectToLogin(); return; }
      const data = await res.json();
      if (res.ok && data.username && $("inp-auth-user")) {
        $("inp-auth-user").value = data.username;
      }
    } catch (_) {}
  }

  const authSaveBtn = $("btn-auth-save");
  if (authSaveBtn) {
    authSaveBtn.addEventListener("click", async () => {
      const newUsername = $("inp-auth-user").value.trim();
      const currentPassword = $("inp-auth-cur").value;
      const newPassword = $("inp-auth-new").value;
      const confirmPassword = $("inp-auth-confirm").value;
      if (!currentPassword) { showToast("请输入当前密码"); return; }
      if (newPassword.length < 4) { showToast("新密码至少需要 4 个字符"); return; }
      if (newPassword !== confirmPassword) { showToast("两次输入的新密码不一致"); return; }

      authSaveBtn.disabled = true;
      authSaveBtn.textContent = "保存中...";
      try {
        const res = await fetch("/api/auth/password", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            current_password: currentPassword,
            new_username: newUsername,
            new_password: newPassword,
            confirm_password: confirmPassword,
          }),
        });
        if (res.status === 401) { redirectToLogin(); return; }
        const data = await res.json();
        if (!res.ok || !data.ok) {
          showToast(data.error || "修改失败");
          return;
        }
        $("inp-auth-cur").value = "";
        $("inp-auth-new").value = "";
        $("inp-auth-confirm").value = "";
        showToast(data.message || "登录密码已更新");
      } catch (err) {
        showToast("请求失败: " + err.message);
      } finally {
        authSaveBtn.disabled = false;
        authSaveBtn.textContent = "保存新密码";
      }
    });
  }

  function toggleSensitiveMask() {
    state.maskSensitive = !state.maskSensitive;
    const label = state.maskSensitive ? "显示完整标识" : "隐藏敏感标识";
    $("btn-toggle-mask").textContent = label;
    const simBtn = $("btn-toggle-mask-sim");
    if (simBtn) simBtn.textContent = label;
    if (state.snap) render(state.snap);
  }
  $("btn-toggle-mask").addEventListener("click", toggleSensitiveMask);
  $("btn-toggle-mask-sim").addEventListener("click", toggleSensitiveMask);

  // ---------- Logout & Polling ----------
  const logoutBtn = $("btn-logout");
  if (logoutBtn) {
    logoutBtn.addEventListener("click", async (e) => {
      e.preventDefault();
      try { await fetch("/api/logout", { method: "POST" }); } catch (_) {}
      window.location.replace("/login");
    });
  }

  async function fetchSnapshot(force) {
    try {
      const res = await fetch(`/api/snapshot${force ? "?refresh=1" : ""}`);
      if (res.status === 401) {
        window.location.replace("/login");
        return;
      }
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      render(await res.json());
    } catch (err) {
      $("poll-error-banner").textContent = "无法连接本地服务: " + err.message;
      $("poll-error-banner").hidden = false;
    }
  }

  $("ind-refresh").addEventListener("click", () => { fetchSnapshot(true); showToast("已刷新"); });

  const initView = window.location.hash.replace(/^#/, "");
  if (VIEW_GROUP[initView]) {
    switchView(initView, false);
  } else {
    history.replaceState(null, "", "#overview");
  }

  fetchSnapshot(false);
  loadTraffic();
  loadCharTheme();
  setInterval(() => {
    if (!document.hidden) fetchSnapshot(false);
  }, 5000);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) fetchSnapshot(false);
  });
})();
