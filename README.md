# OrangeCore ARM64 TextMode Kiosk MVP

橙核 ARM64 TextMode Kiosk MVP 用于验证嵌入式 ARM64 设备从 text mode 启动、自动进入 Chromium Kiosk 界面，并通过本地 Edge Service 安全控制 BL237 N2161 的 16 路数字输出。

## 项目目标

- 设备开机后不进入完整桌面 GUI。
- 系统默认进入 `multi-user.target` text mode。
- 由 `systemd` 启动本地 OrangeCore Edge Service。
- 由 `systemd` 拉起最小 Xorg/xinit 会话。
- Chromium 以 Kiosk 模式打开本地 Web Demo。
- GUI 支持 DO1-DO16 单路控制和有限轮次流水灯测试。
- 界面面向 19 寸触控面板，以大尺寸卡片、图标和少量必要文字完成主要操作。
- 页面以不重叠的顺序轮询实现近实时命令态同步；写入完成后以 Edge 回读结果更新，不做乐观显示。
- IO 默认只读、禁止写入，必须经过现场安全确认后显式启用。
- 后续可通过 GitHub Actions 打包 ARM64 产物。

## MVP 架构

```text
ARM64 Linux
  ├─ systemd multi-user.target
  ├─ orangecore-edge.service     # Go 本地边缘服务，监听 127.0.0.1:8080
  ├─ orangecore-kiosk.service    # xinit + Chromium Kiosk
  ├─ iolibn + SysV SHM           # 厂商驱动与共享内存，由系统镜像提供
  ├─ Web IO 调试台               # Vue 3 + TypeScript + Vite
  └─ deploy/systemd              # 设备端 systemd 单元模板
```

## 目录结构

```text
.
├─ apps/
│  ├─ edge-go/                   # Go 边缘服务 MVP
│  └─ web/                       # Vue/Vite Kiosk Demo
├─ config/                       # 设备配置样例
├─ deploy/
│  ├─ scripts/                   # 设备端运行脚本
│  └─ systemd/                   # systemd service 模板
├─ docs/                         # PRD、架构、设备配置、CI、Codex Goal
├─ scripts/arm64/                # ARM64 设备初始化与检查脚本
└─ .github/workflows/            # GitHub Actions CI 打包
```

## 本地开发

```bash
npm ci
npm run dev:web
```

另一个终端运行 Go 边缘服务：

```bash
cd apps/edge-go
go run ./cmd/orangecore-edge --addr :8080 --web ../web/dist
```

如果前端还没有构建，Go 服务会返回一个最小诊断页，API 仍可使用。

## 环境预检

本仓库应在 Git 工作区中执行；本轮预检结果：

| 项目 | 状态 |
|---|---|
| Git 仓库 | 已确认，当前分支 `main` |
| Node/npm | 已确认，本地为 Node `v24.17.0`、npm `11.13.0` |
| npm 依赖 | 已确认，`npm ci` 可通过 |
| package-lock.json | 已生成并应随代码提交 |
| Go | 已确认，`/Users/tuanwa/.local/go/bin/go version` 为 `go1.26.5 darwin/arm64`；注意命令是 `go version`，不是 `go --version` |

## 构建

```bash
npm run typecheck:web
npm run build:web
npm run build:edge:arm64
npm run package:arm64
```

ARM64 产物默认输出到：

```text
dist/orangecore-edge-linux-arm64
dist/orangecore-arm64-kiosk-mvp_0.3.1_arm64.deb
dist/orangecore-arm64-kiosk-mvp-linux-arm64-v0.3.1.tar.gz
dist/orangecore-arm64-kiosk-mvp-linux-arm64-v0.3.1.sha256
```

目标 ARM64 Linux 设备优先使用 `.deb` 安装包。CI 在 Ubuntu 24.04 runner/container 中构建和检查包；当前 BL237 现场设备为 Ubuntu 20.04.6，安装前必须以 `apt` 依赖解析和设备预检结果为准，不能据此宣称兼容所有发行版：

```bash
sudo apt install ./orangecore-arm64-kiosk-mvp_0.3.1_arm64.deb
sudo reboot
sudo orangecore-kiosk-check
```

推送与 `package.json` 版本一致的 Tag（`0.3.1` 或 `v0.3.1`）后，GitHub Actions 会自动创建对应 GitHub Release，并把 `.deb`、`.tar.gz` 和 SHA-256 校验文件放到 Release Assets。

## BL237 IO 安全边界

Edge 留在 host IPC namespace，直接附加厂商 `iolibn` 创建的 SysV 共享内存，不执行、打包或覆盖 `/usr/sbin/ion` 与 `/usr/sbin/iolibn`。安装包只提供 `/opt/orangecore/config/io.env.example`，不会自动创建有效 `io.env`，所以全新安装默认不允许任何 DO 写入；升级会保留现场已经显式创建的 `io.env`，必须在维护窗口复核其白名单。

禁用状态下仍可检查只读传输：

```bash
curl -fsS http://127.0.0.1:8080/api/io/status
```

正常结果包含 `"enabled":false`、`"kind":"sysv-shm"`、`"state":"ready"` 和 `"feedback":"command_only"`。transport 异常时输出命令值为 `null`，界面显示 `UNKNOWN`，不是 OFF。只有在生产负载断开、现场确认 `0` 为安全 OFF、并阅读 [IO 控制与验收说明](docs/IO_CONTROL.md) 后，才可创建 `io.env` 启用白名单通道。

面向操作人员的名称统一为“流水灯测试”。后端继续保留 `/api/io/chaser`、状态字段 `chaser` 和错误码 `chaser_running`，兼容已经部署的 `0.3.0` 客户端，不做破坏性改名。

## 设备端验证流程

1. 从 GitHub Release 下载 ARM64 `.deb`。
2. 使用 `sudo apt install ./orangecore-arm64-kiosk-mvp_<version>_arm64.deb` 安装。
3. 安装包自动禁用 Display Manager 并设置 `multi-user.target`。
4. 安装包自动启用 `orangecore-edge.service` 和 `orangecore-kiosk.service`。
5. `orangecore-kiosk-browser.sh` 会等待 `http://127.0.0.1:8080/api/health` 就绪后再启动 Chromium。
6. 重启设备，验证是否直接进入 Kiosk 页面。
7. 保持 IO disabled，执行 `sudo orangecore-kiosk-check`，确认共享内存传输只读可用。
8. 仅在安全测试负载上完成逐路控制与 3 轮、500 ms 流水灯验收。
9. 执行 `sudo orangecore-kiosk-collect-evidence`，保存设备端与人工电气验收记录。

详细步骤见：

- `docs/ARM64_DEVICE_SETUP.md`
- `docs/IO_CONTROL.md`
- `docs/CODEX_APP_INITIALIZATION.md`
- `docs/PRD.md`

## 第一阶段成功标准

- `systemctl get-default` 输出 `multi-user.target`。
- 启动后不出现 GNOME/KDE/LXDE 等完整桌面。
- `orangecore-edge.service` 状态为 `active`。
- `orangecore-kiosk.service` 状态为 `active`。
- 屏幕自动进入 OrangeCore Kiosk Demo。
- `/api/health` 返回 `ok`。
- `/api/io/status` 在 IO disabled 时仍返回 `sysv-shm/ready`。
- 单路控制和流水灯只允许 DO1-DO16，完成或停止后全部命令为 OFF。
- 19 寸触控面板上的卡片、图标按钮和状态标识可直接触控，不依赖鼠标悬停；DO 卡片状态与 Edge 回读的 `commandValue` 保持同步。
- 断电重启后可自动恢复界面。

## 当前本地验证结果

已通过：

```bash
npm ci
npm run typecheck:web
npm run test:web
npm run build:web
bash -n deploy/scripts/orangecore-kiosk-browser.sh scripts/arm64/install-device-deps.sh scripts/arm64/setup-textmode-kiosk.sh scripts/arm64/check-device.sh scripts/arm64/collect-acceptance-evidence.sh scripts/package-arm64.sh scripts/package-deb-arm64.sh
```

已通过：

```bash
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run test:edge
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run build:edge:arm64
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run verify
```

`npm run verify` 会执行 Web typecheck/test/build、Go test、linux/arm64 交叉编译，并生成本地 ARM64 部署包。

`0.3.1` 已通过 Web 9 项测试、Go/竞态/ABI 契约测试、linux/arm64 `CGO_ENABLED=0` 构建，以及 `.deb + tar.gz + SHA-256` 包结构检查。BL237 实机已完成 16 路逐路 ON/OFF、16 步流水灯、GUI 启停与 `1920x1080`、`1024x768` 触控界面检查，最终 16 路命令均为 OFF。当前端子全部悬空，因此结果只证明共享内存命令链路，不能替代接入负载后的电气验收。

说明：当前 Codex 执行环境未自动包含 `/Users/tuanwa/.local/go/bin`，因此 Go 相关验证使用了显式 `PATH` 前缀。用户交互式 shell 中可直接运行：

```bash
go version
npm run test:edge
npm run build:edge:arm64
npm run verify
```
