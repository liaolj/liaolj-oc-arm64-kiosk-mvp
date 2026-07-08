# Codex APP 开发约束

本文件是给 Codex APP / Claude Code / OpenCode 等本地开发 Agent 使用的项目入口说明。

## 项目定位

项目名称：OrangeCore ARM64 TextMode Kiosk MVP

目标：验证 ARM64 嵌入式 Linux 设备从 text mode 启动后，自动启动本地 Edge Service，并通过最小 Xorg/xinit 会话进入 Chromium Kiosk 页面。

## 当前阶段

Phase 0：TextMode Kiosk Boot MVP

只做最小闭环，不做完整 MES 业务。

## 技术栈

- Web Demo：Vue 3 + TypeScript + Vite
- Edge Service：Go 标准库 HTTP 服务
- 设备启动：systemd + xinit + Chromium Kiosk
- 目标平台：Linux arm64 / aarch64
- 打包：GitHub Actions 交叉编译 linux/arm64

## 边界约束

1. 不要把 ARM64 设备当作主开发机。
2. 不要长期运行 `npm run dev` 作为生产服务。
3. 不要让 Chromium 以 root 用户运行。
4. 不要直接删除桌面环境，优先禁用 Display Manager，便于回滚。
5. 不要把实时控制逻辑写在网页里。
6. 设备端生产启动必须由 `systemd` 托管。
7. 任何涉及 `/etc/systemd/system`、`/usr/local/bin`、`/opt/orangecore` 的变更，都必须先在 `deploy/` 和 `scripts/` 中体现。
8. MVP 阶段不引入数据库、MQTT Broker、OPC UA、Modbus 等复杂依赖，后续再加。

## 推荐执行顺序

1. 阅读 `docs/PRD.md`。
2. 阅读 `docs/ARM64_DEVICE_SETUP.md`。
3. 本地验证 Web Demo 可构建。
4. 本地验证 Go Edge Service 可编译。
5. 交叉编译 linux/arm64 二进制。
6. 按 `docs/CODEX_GOAL_PHASE_0.md` 执行 Goal。
7. 最后更新 README 和文档中的实际验证结果。

## 常用命令

```bash
npm install
npm run build:web
npm run build:edge:arm64
```

Go 服务本地运行：

```bash
cd apps/edge-go
go run ./cmd/orangecore-edge --addr :8080 --web ../web/dist
```

Web Demo 本地运行：

```bash
npm run dev:web
```

## Definition of Done

Phase 0 完成必须满足：

- Web Demo 可以构建出 `apps/web/dist`。
- Go Edge Service 可以本地编译。
- Go Edge Service 可以交叉编译 linux/arm64。
- GitHub Actions 中至少包含 Web build、Go test、arm64 package 三个步骤。
- `deploy/systemd` 中包含 edge 与 kiosk 两个 service。
- `scripts/arm64` 中包含设备初始化与检查脚本。
- 文档能让新 Agent 在不反问的情况下继续执行设备端验证。

## 提交规范建议

建议小步提交：

- `chore: initialize arm64 kiosk mvp scaffold`
- `docs: add phase 0 prd and device setup guide`
- `feat(edge): add local health api service`
- `feat(web): add kiosk demo dashboard`
- `ci: add linux arm64 package workflow`
