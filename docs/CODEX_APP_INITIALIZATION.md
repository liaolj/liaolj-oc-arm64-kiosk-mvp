# Codex APP 初始化说明

本文档用于在当前项目中启动 Codex APP 开发前，让 Agent 快速理解任务边界、目录结构和验证方式。

## 1. 当前项目

- 项目：OrangeCore ARM64 TextMode Kiosk MVP
- 阶段：Phase 0
- 根目录：`oc-arm64-kiosk-mvp`
- 目标设备：ARM64 嵌入式 Linux 设备
- 最终形态：text mode 启动后自动进入 Chromium Kiosk 页面

## 2. Agent 必读文件

按顺序阅读：

1. `AGENTS.md`
2. `README.md`
3. `docs/PRD.md`
4. `docs/ARCHITECTURE.md`
5. `docs/ARM64_DEVICE_SETUP.md`
6. `docs/CODEX_GOAL_PHASE_0.md`

## 3. 开发边界

Codex APP 在 Phase 0 中只允许做：

- 修复 Web Demo 构建问题。
- 修复 Go Edge Service 构建问题。
- 完善 ARM64 交叉编译脚本。
- 完善 systemd service 模板。
- 完善设备端安装/检查脚本。
- 完善 GitHub Actions 打包流程。
- 完善 README 与文档。

暂不做：

- MES 业务功能。
- 设备协议真实接入。
- 数据库引入。
- AI 推理。
- Docker/K3s。
- OTA 升级。
- 用户权限与登录。

## 4. 本地验证命令

```bash
npm ci
npm run verify
```

`npm run verify` 会执行 Web typecheck/build、Go test、linux/arm64 交叉编译，并生成 `dist/orangecore-arm64-kiosk-mvp-linux-arm64-v<package.json version>.tar.gz`。

如果只验证 Go：

```bash
npm run test:edge
npm run build:edge:arm64
```

如果只验证 Web：

```bash
npm run typecheck:web
npm run build:web
```

## 5. 设备端验证命令

在 ARM64 设备上：

```bash
sudo bash scripts/arm64/install-device-deps.sh
sudo bash scripts/arm64/setup-textmode-kiosk.sh
sudo reboot
```

重启后：

```bash
sudo bash scripts/arm64/check-device.sh
sudo bash scripts/arm64/collect-acceptance-evidence.sh
```

## 6. Codex APP 推荐 Prompt

```text
请基于当前仓库执行 Phase 0：ARM64 TextMode Kiosk Boot MVP。

目标：让项目可以在 ARM64 Linux 设备上以 systemd multi-user.target 启动，不进入完整桌面 GUI，由 systemd 启动 Go Edge Service，并由 xinit/Xorg 拉起 Chromium Kiosk 打开 http://127.0.0.1:8080。

请先阅读 AGENTS.md、README.md、docs/PRD.md、docs/ARM64_DEVICE_SETUP.md、docs/CODEX_GOAL_PHASE_0.md。

执行要求：
1. 不扩展 MES 业务功能。
2. 不引入数据库、MQTT、Docker/K3s、OTA。
3. 优先修复构建、脚本、systemd、CI 和文档一致性。
4. 在开发机具备 Go 1.22+ 时保证 npm run verify 可以通过；缺 Go 时必须明确记录阻塞并交给 CI/具备 Go 的机器验证。
5. 保证 GitHub Actions 能生成 linux/arm64 包。
6. 输出最后的验证结果、变更清单、设备端下一步操作。
```

## 7. 完成后需要更新

每轮 Codex APP 执行完成后，应更新：

- `README.md` 中的实际执行结果。
- `docs/ARM64_DEVICE_SETUP.md` 中的设备验证记录。
- `docs/CODEX_GOAL_PHASE_0.md` 中的完成状态。
- 如有实际设备型号，应补入验收记录表。
