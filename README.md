# OrangeCore ARM64 TextMode Kiosk MVP

橙核 ARM64 TextMode Kiosk MVP 是一个用于验证嵌入式 ARM64 设备从 text mode 启动、自动进入 Chromium Kiosk 界面、并运行本地边缘 Web 服务的最小可行项目。

## 项目目标

- 设备开机后不进入完整桌面 GUI。
- 系统默认进入 `multi-user.target` text mode。
- 由 `systemd` 启动本地 OrangeCore Edge Service。
- 由 `systemd` 拉起最小 Xorg/xinit 会话。
- Chromium 以 Kiosk 模式打开本地 Web Demo。
- 后续可通过 GitHub Actions 打包 ARM64 产物。

## MVP 架构

```text
ARM64 Linux
  ├─ systemd multi-user.target
  ├─ orangecore-edge.service     # Go 本地边缘服务，监听 127.0.0.1:8080
  ├─ orangecore-kiosk.service    # xinit + Chromium Kiosk
  ├─ Web Demo                    # Vue 3 + TypeScript + Vite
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
dist/orangecore-arm64-kiosk-mvp_0.2.0_arm64.deb
dist/orangecore-arm64-kiosk-mvp-linux-arm64-v0.2.0.tar.gz
dist/orangecore-arm64-kiosk-mvp-linux-arm64-v0.2.0.sha256
```

Ubuntu 24.04 ARM64 设备优先使用 `.deb` 安装包：

```bash
sudo apt install ./orangecore-arm64-kiosk-mvp_0.2.0_arm64.deb
sudo reboot
sudo orangecore-kiosk-check
```

推送与 `package.json` 版本一致的 Tag（`0.2.0` 或 `v0.2.0`）后，GitHub Actions 会自动创建对应 GitHub Release，并把 `.deb`、`.tar.gz` 和 SHA-256 校验文件放到 Release Assets。

## 设备端验证流程

1. 从 GitHub Release 下载 Ubuntu 24.04 ARM64 `.deb`。
2. 使用 `sudo apt install ./orangecore-arm64-kiosk-mvp_<version>_arm64.deb` 安装。
3. 安装包自动禁用 Display Manager 并设置 `multi-user.target`。
4. 安装包自动启用 `orangecore-edge.service` 和 `orangecore-kiosk.service`。
5. `orangecore-kiosk-browser.sh` 会等待 `http://127.0.0.1:8080/api/health` 就绪后再启动 Chromium。
6. 重启设备，验证是否直接进入 Kiosk 页面。
7. 执行 `sudo orangecore-kiosk-check` 和 `sudo orangecore-kiosk-collect-evidence`，保存设备端验收记录。

详细步骤见：

- `docs/ARM64_DEVICE_SETUP.md`
- `docs/CODEX_APP_INITIALIZATION.md`
- `docs/PRD.md`

## 第一阶段成功标准

- `systemctl get-default` 输出 `multi-user.target`。
- 启动后不出现 GNOME/KDE/LXDE 等完整桌面。
- `orangecore-edge.service` 状态为 `active`。
- `orangecore-kiosk.service` 状态为 `active`。
- 屏幕自动进入 OrangeCore Kiosk Demo。
- `/api/health` 返回 `ok`。
- 断电重启后可自动恢复界面。

## 当前本地验证结果

已通过：

```bash
npm ci
npm run typecheck:web
npm run build:web
bash -n deploy/scripts/orangecore-kiosk-browser.sh scripts/arm64/install-device-deps.sh scripts/arm64/setup-textmode-kiosk.sh scripts/arm64/check-device.sh
```

已通过：

```bash
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run test:edge
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run build:edge:arm64
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run verify
```

`npm run verify` 会执行 Web typecheck/build、Go test、linux/arm64 交叉编译，并生成本地 ARM64 部署包。

已补充浏览器渲染检查：用本机 Google Chrome/Playwright 打开本地 Edge Service，确认 `/api/health`、`/api/device/status` 可访问，且 Kiosk 页面在 `1280x720` 与 `1024x768` 视口下完整显示。

说明：当前 Codex 执行环境未自动包含 `/Users/tuanwa/.local/go/bin`，因此 Go 相关验证使用了显式 `PATH` 前缀。用户交互式 shell 中可直接运行：

```bash
go version
npm run test:edge
npm run build:edge:arm64
npm run verify
```
