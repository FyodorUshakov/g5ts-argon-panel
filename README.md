# ZTE G5TS Argon 管理面板 (`g5ts-argon-panel`)

为 **中兴 G5TS 5G CPE**（四核 ARM Cortex-A53 `aarch64` / OpenWrt Linux `5.4.154`）打造的轻量级独立管理面板。

采用纯 Go 标准库单二进制 + 完整复刻 **OpenWrt LuCI Argon (`jerrykuku/luci-theme-argon` v3.2.3)** 设计体系，**零外部 CDN 依赖**、**零原厂固件侵入**（监听独立局域网端口，不覆盖原厂 `80/443` WebUI），原生 `arm64` 静态二进制仅 **`7.6 MB`**，路由器实测常驻内存 `VmRSS` 仅 **`8.6–9.5 MB`**（私有堆 `RssAnon ~2.6–3.2 MB`）。

---

## 核心功能

- **Argon v3.2.3 桌面与移动端双端适配**
  - 原生深色 / 浅色 / 跟随系统三态切换，移动端抽屉菜单与窄屏响应式布局，`#hash` 路由刷新不丢页。
- **状态概览与实时遥测**
  - 系统硬件标识与 Linux 内核版本、内存使用、真实 `/proc/stat` CPU 负载（绕开 ZTE 闭源内核 D 状态线程导致的 `loadavg` 虚高）、CPU/射频/PMU 温度、实时上下行速率折线图、局域网接入设备列表。
- **5G 蜂窝信号、锁频锁小区与双模式邻区扫描**
  - 10 维 5G SA/NSA 射频与 CA 载波参数（RSRP / RSRQ / SINR / PCI / ARFCN / 频段 / 带宽等）、SIM 卡与签约 AMBR/QCI 信息。
  - 邻区提供 **无感刷新**（不断网）与 **二次确认深度全频扫描**（解析 `pci/arfcn/band/rsrp`）。
- **运营商短信锚点流量校准（四大运营商内置）**
  - 内置中国电信（`10001 / 108`）、中国联通（`10010 / CXLL`）、中国移动（`10086 / CXLL`）、中国广电（`10099 / CXLL`）查询策略与备选指令。
  - 支持多流量包明细汇总、定向与通用流量分离、长短信拼接稳定性等待，以及基于锚点重置的零重复计数本机估算（持久化至 `/cache/g5ts_traffic.json`）。
- **双栏对话气泡短信中心**
  - 按号码聚合会话、打开未读自动标为已读 + 主界面一键全部已读、进入默认滚动到最新消息、快捷回复、验证码一键复制、批量勾选删除与一键勾选重复短信。
- **同源鉴权内置 Web 终端（`ttyd`）**
  - 在 `系统 -> 终端` 中通过同源 HTTP + WebSocket 反向代理接入本机 `ttyd`（`192.168.0.1:7305`），自动读取 `/etc/init.d/ttyd` 鉴权信息，免浏览器 Basic Auth 二次弹窗。
- **独立账号认证与密码修改**
  - 加盐迭代 SHA-256 持久化存储（`/cache/g5ts_auth.json`），支持在界面随时修改用户名与密码，不硬编码进启动脚本。
- **外置按需加载的角色主题系统**
  - 在 `系统 -> 管理与重启 -> Argon 主题设置` 中切换角色主题，仅通过 CSS 变量克制替换主强调色（无渐变发光，保持中性灰阶与卡片边框）。
  - 支持独立的 **「应用角色主题色」开关**（可自由搭配角色登录背景 + Argon 默认蓝）及单角色 **`contain` / `cover`** 适配模式。
  - 立绘图片严格外置在 `/cache/g5ts_themes/`（本机为 `./themes/`），通过 `/themes/<file>?v=<mtime>` 按需加载且不打包进二进制；未放图时自动降级为干净水印画布，零 404 报错。

---

## 前置条件：获取 Root 与持久化固化

安装到路由器前，需先取得 ZTE G5TS 的 Root SSH 权限并配置抗 FOTA 持久化守卫：

- 初始提权参考：[mariusangelmann/zte-g5ts-privilege-escalation](https://github.com/mariusangelmann/zte-g5ts-privilege-escalation)
- 完整分区分析、`zt_boot.sh` v6 自愈守卫逻辑与安全加固步骤见：**[docs/PREREQUISITES.md](docs/PREREQUISITES.md)**
- **用你自己的 AI Agent 一键带飞部署**：[docs/PREREQUISITES.md 第 6 节](docs/PREREQUISITES.md#6-给其他玩家如何让你的-ai-agent-按这套方法一步步落地) 提供了可直接复制的两阶段提示词（阶段一：协助获取 Root + SSH 公钥/备用密码双保险与抗 FOTA 固化；阶段二：本机只读预演 + 交叉编译 `arm64` 安装验收）。
- 脱敏版守卫脚本模板见：[scripts/zt_boot.sh.example](scripts/zt_boot.sh.example)

---

## 快速开始

### 1. 本机开发预览（SSH 只读直连 CPE）

默认处于**严格只读保护模式**（未传 `-allow-write`），所有写入/锁频/发短信/重启操作仅展示精确 `ubus` 命令并做安全预演，绝不修改路由器：

```powershell
# PowerShell
$env:CPE_PASS = "你的路由器SSH密码"
go run . -addr 127.0.0.1:8090 -mode ssh -ssh-host 192.168.0.1 -poll 5
```

打开浏览器访问 `http://127.0.0.1:8090`，首次初始凭据默认 **`root` / `114514`**（也可通过 `-auth-pass` 或环境变量 `G5TS_AUTH_PASS` 指定；登录后可在「系统 -> 管理与重启 -> 面板登录密码」随时修改密码，用户名建议保持 `root` 不动）。

### 2. 交叉编译为原生 `arm64` 并部署到路由器

ZTE G5TS 为四核 Cortex-A53 64 位 `aarch64` 用户态，推荐直接编译原生 `arm64` 静态二进制：

```powershell
# PowerShell
$env:GOOS = "linux"
$env:GOARCH = "arm64"
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags="-s -w" -o g5ts_panel .
```

上传至路由器 `/cache/g5ts_panel` 并配合 `procd` 托管（参考 [scripts/zt_boot.sh.example](scripts/zt_boot.sh.example) 中的 `/etc/init.d/g5ts-panel`）：

```sh
# 路由器端启动参数（LAN-only，本地直连 ubus）
/cache/g5ts_panel \
    -addr 192.168.0.1:20325 \
    -mode local \
    -allow-write \
    -poll 5 \
    -mem-limit 12
```

### 3. 自定义主题与登录页立绘（默认打包为纯色主题，按需让你的 Agent 定制）

本仓库**默认启用「纯色极简」主题（Argon 原生蓝 `#5e72e4`）**，不包含任何第三方官图或同人立绘文件，开箱即用零外部资源依赖。

如果你想要自己喜欢的角色配色或登录页背景图，**直接把想法和原图交给你的 AI Agent 定制即可**：
- 只需放图复用现有槽位：让 Agent 把原图高品质压缩为 `.webp`（建议 2K 以内、`WebP Q84–Q88`）放入本机 `./themes/<id>.webp` 或路由器 `/cache/g5ts_themes/<id>.webp`，面板无需重启即可自动识别并启用。
- 新增任意自定义角色 / 主题色：让 Agent 同步修改 `theme.go`（注册 ID、色名与默认 `contain`/`cover` 模式）、`web/styles.css`（添加 `:root[data-char-theme="<id>"]` 配色变量及桌面/移动端 `object-position` 焦点微调）以及 `web/index.html`、`web/login.html` 的防闪烁白名单正则，重新编译上传即可。

---

## 单元测试

```powershell
go vet .
go test -v ./...
```

---

## 致谢与许可

- 本项目统一采用 **[Apache License 2.0](LICENSE)** 开源发布（与上游 Argon 主题保持一致）。
- 前端视觉框架与基础样式基于 [jerrykuku/luci-theme-argon](https://github.com/jerrykuku/luci-theme-argon)（v3.2.3，Apache-2.0 License，详见 [web/argon/LICENSE](web/argon/LICENSE)）。
- 设备 Root 提权前置方案参考 [mariusangelmann/zte-g5ts-privilege-escalation](https://github.com/mariusangelmann/zte-g5ts-privilege-escalation)。
