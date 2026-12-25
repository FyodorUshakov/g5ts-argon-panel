# 前置条件：ZTE G5TS 获取 Root、SSH 固化与抗 FOTA 自愈逻辑

> **合规与安全提示**：本指南仅适用于**自有设备**在受信任局域网（LAN）内的研究、维护与自定义管理面板部署。请勿在未授权设备上使用，也切勿将 SSH、Web 终端或管理面板暴露至公网（WAN）。

安装本管理面板前，路由器需要具备 **持久化 Root SSH**（可选配 `ttyd` 以启用面板内置 Web 终端）。本文梳理从获取 Root 到 `procd + fw3 + /cache` 三层持久化自愈架构的完整前置逻辑。

---

## 1. 获取初始 Root 权限

中兴 G5TS（四核 Cortex-A53 `aarch64`，Linux `5.4.154` OpenWrt，固件如 `BD_SEECOMG5TSV1.0.0B07` / `BD_MEDGEG5TSV1.0.0B07`）出厂不开放 SSH 服务。

初始 Root 提权依赖开源 PoC 项目：
- **[mariusangelmann/zte-g5ts-privilege-escalation](https://github.com/mariusangelmann/zte-g5ts-privilege-escalation)**

其核心特征：
- 基于已登录管理员 Web 会话实现向 `uid=0 (root)` 的提权；
- **无需拆机、无需刷第三方固件、无需内核漏洞、无需重启**；
- 仓库内自带验证与回退工具，请以原项目文档为准完成初始 Root Shell 获取。

### 常见疑问：后续固件升级把提权漏洞修补后，Root 还在吗？

**在不在，取决于你如何做持久化，而不取决于漏洞本身。**
- 漏洞只是一次性的“敲门砖”，一旦拿到 Root 并将 SSH 服务与复活守卫部署到持久化分区，后续是否还能连上 SSH 取决于两件事：
  1. SSH 二进制、密钥与守卫脚本所在分区没有被 FOTA 清空；
  2. 系统启动链路中的触发钩子在 FOTA 后仍能重新拉起 `init.d` 与 `procd`。

---

## 2. ZTE G5TS 分区布局与落盘策略

实机排查中兴 G5TS 的存储结构，不同分区在重启与 A/B 分区 FOTA 升级时的表现差异极大：

| 路径 | 底层介质 / 角色 | FOTA 升级风险 | 推荐存放内容 |
| :--- | :--- | :--- | :--- |
| `/`（`rootfs` / `overlay`） | 系统根文件系统与 `/etc/init.d`、`/usr/local/bin` | **高**：A/B 切换或全量更新可能重置 | 仅放运行期可自动重建的 `init.d` 脚本、软链接与副本 |
| `/etc_rw/` | 持久化可写配置分区（保存 UCI、NV 与自定义脚本） | **低**：重启保留，跨版本升级通常保留配置 | 轻量的 `zt_boot.sh` 守卫脚本、`/etc_rw/ztessh/`、`authorized_keys`（**切勿往此塞大体积文件**） |
| `/cache/`（`ubi3:cache`） | `107 MB` UBIFS 独立数据分区（空闲约 `86 MB`） | **极低**：不参与 rootfs 刷写 | `ztessh_master.bin`、`ttyd_master.bin`、`g5ts_panel`、主机密钥备份、`g5ts_*.json` 状态文件、`/cache/g5ts_themes/*.webp` 外置主题图 |

**核心原则**：绝不修改底层 bootloader / 分区表，所有大文件统一放 `/cache/`，`/etc_rw/` 只放极轻量的守卫脚本与配置。

---

## 3. SSH 公钥证书与备用密码落盘路线（双保险防失联）

拿到初始 root shell 后，配置持久化 SSH（如静态 `ztessh`）时推荐采用 **「公钥主登录 + 强随机备用密码 + Hostkey 备份」** 三件套，避免换电脑或丢密钥后锁死自己：

1. **生成并写入 SSH 公钥（主认证）**
   - 在本机生成独立密钥对（如 `ssh-keygen -t ed25519 -C "g5ts-admin"`，若已有公钥可直接复用 `.pub`）；
   - 将公钥内容**双份落盘**并设为 `0600`：
     - 主路径：`/etc_rw/authorized_keys`
     - FOTA 备份：`/cache/authorized_keys`
   - 后续 `zt_boot.sh` 会自动将上述公钥同步到运行目录 `/etc_rw/ztessh/authorized_keys`（仅在内容变化或缺失时写入，零多余损耗）。
2. **生成并写入强随机备用密码（防失联兜底）**
   - 为你的设备单独生成一串高强度随机密码（不要复用原厂 WebUI 密码，也不要直接照抄模板占位符）；
   - 写入 `/etc_rw/ztessh/pass`（`printf '%s' '<你的随机SSH密码>' > /etc_rw/ztessh/pass && chmod 600 /etc_rw/ztessh/pass`，注意**不要带末尾换行符**）；
   - 将同一串新生成的密码填入你本机即将上传的 `/etc_rw/zt_boot.sh` 兜底恢复段（`if [ ! -s "$Z/pass" ]`），这样即使 `/etc_rw/ztessh/pass` 被误删也能自动复原。
3. **备份 SSH Hostkey（防止重连报主机指纹变化）**
   - 首次启动 `ztessh` 生成 `/etc_rw/ztessh/hostkey` 后，顺手备份一份到 `/cache/ztessh_hostkey.bak`（`chmod 600`），FOTA 或异常丢失时由 `zt_boot.sh` 自动恢复。
4. **验收原则**
   - **切勿在未验证前关闭当前 root 会话**：必须新开终端分别实测「公钥免密登录」和「备用密码登录」均成功，再收尾。

---

## 4. 固化与防呆自愈逻辑（`zt_boot.sh` v6）

完整脱敏模板见 [scripts/zt_boot.sh.example](../scripts/zt_boot.sh.example)。这套方案由 **三层机制** 协同工作，避免“脚本与 `procd` 互抢进程”或“反复写 Flash 损耗 NAND”的常见坑：

```text
开机 / 防火墙重载 (fw3)
   │
   ▼
UCI firewall.zt_guard (include script)
   │
   ▼
/etc_rw/zt_boot.sh  ──▶ 原子锁 mkdir /tmp/zt_boot.lock（防并发竞争）
   │
   ├─ 1. 完整性校验（健康时零 Flash 写入）
   │     ├─ 校验 /etc_rw/ztessh/ztessh 的 SHA256，损坏/缺失时从 /cache/ztessh_master.bin 原子替换
   │     ├─ 同步 /etc_rw/authorized_keys（或 /cache/authorized_keys）与 hostkey 备份
   │     └─ 校验 /usr/local/bin/ttyd 的 SHA256，FOTA 清空 /overlay 后自动从 /cache/ttyd_master.bin 恢复
   │
   ├─ 2. Post-FOTA 复活（仅在文件缺失时重建）
   │     ├─ 重建 /etc/init.d/ztessh     + enable -> /etc/rc.d/S99ztessh
   │     ├─ 重建 /etc/init.d/ttyd       + enable -> /etc/rc.d/S98ttyd
   │     └─ 重建 /etc/init.d/g5ts-panel + enable -> /etc/rc.d/S97g5ts-panel
   │
   └─ 3. 进程托管完全交由 procd
         ├─ 检查 pidof，仅在未运行时调用 /etc/init.d/<svc> start
         ├─ ttyd 与 g5ts-panel 启动前检查 br-lan 是否已就绪 192.168.0.1（防绑定 LAN IP 失败）
         └─ 每个服务由 procd 配置 respawn 3600 5 5，崩溃自动拉起
```

### 为什么拆分 `--repair-only` 与完整模式？

- **`init.d` 启动前（`start_service`）** 调用 `/etc_rw/zt_boot.sh --repair-only`：只做文件 SHA256 校验与恢复，不反向调用 `init.d`，彻底避免递归死锁。
- **`fw3` 防火墙重载钩子** 调用 `/etc_rw/zt_boot.sh`（默认 `full` 模式）：执行完整文件校验、FOTA 后 `init.d` 重建与兜底拉起。

### 注册 `fw3` 自愈触发钩子

将脱敏模板按你的实际 SHA256 与密码改好后上传到 `/etc_rw/zt_boot.sh`（`chmod 755`），再通过 UCI 挂载到 OpenWrt `firewall3`：

```sh
uci set firewall.zt_guard=include
uci set firewall.zt_guard.type='script'
uci set firewall.zt_guard.path='/etc_rw/zt_boot.sh'
uci set firewall.zt_guard.family='any'
uci set firewall.zt_guard.reload='1'
uci commit firewall

# 手动试跑一次并检查日志
/etc_rw/zt_boot.sh
cat /tmp/z_boot.log
```

---

## 5. 安全加固检查清单

在部署面板前，建议逐项确认：

1. **WAN 侧隔离**：检查 `zone_wan_input` 策略确认外网 IPv4/IPv6 均拒绝入站访问 `22 / 80 / 443 / 7305 / 20325` 端口；
2. **LAN-only 监听**：`g5ts-panel` 与 `ttyd` 均明确绑定在 `192.168.0.1`（不监听 `0.0.0.0`），并选用非临时端口范围（`< 32768`）的独立自定义端口；
3. **凭据不硬编码**：面板登录密码以加盐 SHA-256 独立保存在 `/cache/g5ts_auth.json`（权限 `0600`），不在 `init.d` 或 `zt_boot.sh` 命令行中传明文密码；
4. **SSH 推荐密钥优先**：在 `/etc_rw/authorized_keys` 与 `/cache/authorized_keys` 双备份公钥，并修改强随机密码；
5. **保留原厂 WebUI 通道**：本面板监听独立端口，不修改或替换原厂 `80/443` 端口；如需极少改动 Wi-Fi / Mesh 等原厂高度耦合模块，可直接从面板快捷入口跳转原厂 WebUI。

---

## 6. 给其他玩家：如何让你的 AI Agent 按这套方法一步步落地

如果你使用具备终端与代码执行能力的 AI 编程 Agent（如 Antigravity、Claude Code、Codex、Cursor 等），可以把下面两段提示词按顺序发给你的 Agent，让它先带你拿到 Root 并完成防呆固化，再自动编译安装本面板。

> **安全边界提醒**：把任务交给 Agent 前，请确认你正在操作的是**自己拥有且处于本地局域网内**的 ZTE G5TS；涉及路由器管理员密码或新设 SSH 密码时，只在本机临时会话提供，不要写进公开仓库。

### 阶段一提示词：获取 Root、开启 SSH 并完成抗 FOTA 固化

直接复制以下内容发给你的 Agent（把尖括号里的占位信息换成你的实际情况）：

````markdown
我有一台局域网内的中兴 ZTE G5TS 5G CPE（地址 <192.168.0.1>，原厂后台管理员密码 <你的后台密码>）。
请你严格按以下安全边界和步骤，帮我获取 Root、配置持久化 SSH，并建立抗重启/抗 FOTA 的自愈守卫：

【硬性安全边界】
1. 绝对不要触碰底层 bootloader、分区表或内核分区，不刷第三方固件；
2. 绝对不要覆盖原厂 80/443 WebUI 端口，也不要把任何端口暴露到公网（WAN）；
3. 任何写入路由器前的关键步骤，先向我汇报改动文件清单与风险，经我确认后再执行；
4. 所有上传的二进制文件必须先比对本地与路由器端 SHA256 一致后，再原子替换（mv）。

【分步目标】
1. 调研并参考 https://github.com/mariusangelmann/zte-g5ts-privilege-escalation 的说明，先核对我的固件版本是否适用，再协助我通过已登录的原厂管理员会话拿到初始 root shell（全程无需重启）。
2. 拿到 root 后先做只读体检：检查 `uname -a`、`/proc/cpuinfo`（确认是否为 aarch64）、`df -h`（确认 `/cache` 和 `/etc_rw` 可用空间）、以及 WAN 防火墙规则是否拒绝外网入站。
3. 按本仓库 `docs/PREREQUISITES.md` 第 3 节的路线配置 SSH 双保险（绝不照抄示例占位符）：
   - 将静态 SSH 服务（如 ztessh 或静态 dropbear）主副本存放到 `/cache/`；
   - 读取我本机的 SSH 公钥（如 `~/.ssh/id_ed25519.pub`，没有则先引导生成），双份写入 `/etc_rw/authorized_keys` 和 `/cache/authorized_keys`（`chmod 600`）；
   - 为我随机生成一串高强度 SSH 备用密码，无换行写入 `/etc_rw/ztessh/pass`（`chmod 600`）并同步填进 `/etc_rw/zt_boot.sh` 的缺失兜底恢复段；
   - 首次启动 SSH 后备份 `/etc_rw/ztessh/hostkey` 到 `/cache/ztessh_hostkey.bak`（`chmod 600`）；
   - 可选在 `/cache/` 部署绑定 `192.168.0.1:7305` 且带独立随机 Basic Auth 密码的 `ttyd`（供后续面板内置终端使用）。
4. 参考本仓库的 `scripts/zt_boot.sh.example`，在 `/etc_rw/zt_boot.sh` 部署双模式自愈守卫（`--repair-only` 与完整模式，带 `/tmp/zt_boot.lock` 原子锁，健康时零 Flash 写入），通过 UCI `firewall.zt_guard` include 挂接 `fw3`，所有守护进程交由 `procd` 托管（`respawn 3600 5 5`）。
5. 实测验证：不重启路由器、也不关闭当前会话的前提下，新开终端分别验证「SSH 公钥免密登录」和「SSH 备用密码登录」均正常，确认 `/etc_rw/zt_boot.sh` 试跑日志无报错、WAN 侧未开放 22/7305 端口，并将生成的随机备用密码汇总给我留存。完成后再进入面板安装阶段。
````

### 阶段二提示词：本机预览验证 + 编译安装本面板

当阶段一完成、你已经可以通过 SSH 登录路由器 `root@192.168.0.1` 后，克隆本仓库并把下面这段提示词发给你的 Agent：

````markdown
我已经打通了中兴 G5TS（192.168.0.1:22）的持久化 Root SSH，并部署了 `/etc_rw/zt_boot.sh` 自愈守卫。
现在请基于当前 `g5ts-argon-panel` 仓库，按以下流程帮我验证并安装管理面板：

1. 本机只读预演：先在本机运行 `go vet . && go test ./...`，再以默认只读模式启动本机预览（`go run . -addr 127.0.0.1:8090 -mode ssh -ssh-host 192.168.0.1 -poll 5`，通过环境变量 `CPE_PASS` 传入我的 SSH 密码），确认 5G 信号、短信、流量统计读取正常。
2. 原生编译：为路由器交叉编译原生 64 位静态二进制（`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w"`）。
3. 部署与守护：
   - 将二进制上传至 `/cache/g5ts_panel.new` 并校验 SHA256，无误后原子替换为 `/cache/g5ts_panel`（`chmod 755`）；
   - 创建 `/etc/init.d/g5ts-panel` 并启用（`START=97`，`USE_PROCD=1`，绑定局域网 `192.168.0.1:<自定义端口，建议小于32768>`，参数 `-mode local -allow-write -poll 5 -mem-limit 12`，不要把面板密码硬编码进启动脚本）；
   - 确保 `/etc_rw/zt_boot.sh` 同步包含 `g5ts-panel` 的 FOTA 复活段。
4. 验收报告：启动服务后（不重启路由器），检查 `http://192.168.0.1:<端口>/login` 与 `/api/theme` 返回 200，确认监听仅绑定 LAN IP，并汇报进程的 `VmRSS` / `RssAnon` 与路由器 `MemAvailable` 内存占用情况。首次面板默认登录凭据为 `root` / `114514`（登录后可在「系统 -> 管理与重启 -> 面板登录密码」自行修改密码，用户名建议保持 `root` 不动）。
5. （可选）自定义主题：本仓库默认打包的是纯色极简主题（Argon 原生蓝，无任何内置立绘）。如果我想定制自己喜欢的角色主题或登录页背景，直接把需求与原图路径发给你——请你帮我压缩为 2K 以内高品质 WebP 传到路由器 `/cache/g5ts_themes/<id>.webp`，并按需在 `theme.go`、`web/styles.css`（配色变量与桌面/移动端 `object-position` 构图）、`web/index.html`、`web/login.html` 中增改对应主题槽位后重新编译部署。
````

