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
npm install
npm run dev:web
```

另一个终端运行 Go 边缘服务：

```bash
cd apps/edge-go
go run ./cmd/orangecore-edge --addr :8080 --web ../web/dist
```

如果前端还没有构建，Go 服务会返回一个最小诊断页，API 仍可使用。

## 构建

```bash
npm run build:web
npm run build:edge:arm64
```

ARM64 产物默认输出到：

```text
dist/orangecore-edge-linux-arm64
```

## 设备端验证流程

1. 在 ARM64 设备上安装最小依赖。
2. 禁用 Display Manager。
3. 设置系统默认启动到 `multi-user.target`。
4. 安装 `orangecore-edge.service` 和 `orangecore-kiosk.service`。
5. 重启设备，验证是否直接进入 Kiosk 页面。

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
