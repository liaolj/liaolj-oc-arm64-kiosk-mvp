# Codex Goal：Phase 0 - ARM64 TextMode Kiosk Boot MVP

## Goal 名称

Phase 0：ARM64 TextMode Kiosk Boot MVP

## 背景

当前仓库用于验证 OrangeCore ARM64 嵌入式设备启动链路。设备原系统可能带完整 GUI，但本阶段目标是不进入完整桌面，而是从 text mode 启动后自动进入 Chromium Kiosk 页面。

## 目标

完成一个可构建、可部署、可验证的最小闭环：

```text
systemd multi-user.target
  → orangecore-edge.service
  → orangecore-kiosk.service
  → xinit/Xorg
  → Chromium Kiosk
  → http://127.0.0.1:8080
```

## 任务清单

### T1：确认工程结构

- 确认 `apps/web` 可作为 Web Demo 工程。
- 确认 `apps/edge-go` 可作为 Edge Service 工程。
- 确认 `deploy/systemd` 存放 service 模板。
- 确认 `scripts/arm64` 存放设备端脚本。

### T2：Web Demo

- 能显示 OrangeCore Kiosk 状态页面。
- 能调用 `/api/health`。
- 能调用 `/api/device/status`。
- 能在 1024px 以上屏幕全屏显示。
- 构建命令可通过。

### T3：Go Edge Service

- 提供 `/api/health`。
- 提供 `/api/device/status`。
- 托管 Web 静态文件。
- Web dist 缺失时提供诊断页。
- 支持 linux/arm64 交叉编译。

### T4：设备启动配置

- systemd edge service 模板存在。
- systemd kiosk service 模板存在。
- Kiosk 启动脚本存在。
- 设备安装脚本存在。
- 设备检查脚本存在。
- 禁用桌面和回滚路径有文档。

### T5：CI 打包

- GitHub Actions 能执行 Web build。
- GitHub Actions 能执行 Go test。
- GitHub Actions 能生成 linux/arm64 二进制。
- GitHub Actions 能打包产物。

### T6：文档一致性

- README 与实际目录一致。
- PRD 与实现范围一致。
- ARM64 设备配置手册与脚本一致。
- Codex APP 初始化说明可直接作为后续 Prompt 使用。

## 验证命令

开发机验证：

```bash
npm install
npm run verify
```

拆分验证：

```bash
npm run typecheck:web
npm run build:web
npm run test:edge
npm run build:edge:arm64
```

设备端验证：

```bash
sudo bash scripts/arm64/install-device-deps.sh
sudo bash scripts/arm64/setup-textmode-kiosk.sh
sudo reboot
sudo bash scripts/arm64/check-device.sh
```

## 结束条件

满足以下条件后，Phase 0 可标记完成：

- [ ] 本地 Web build 通过。
- [ ] 本地 Go test 通过。
- [ ] linux/arm64 交叉编译通过。
- [ ] CI 工作流存在且逻辑完整。
- [ ] ARM64 设备重启后不进入桌面。
- [ ] ARM64 设备自动显示 Kiosk 页面。
- [ ] `/api/health` 返回正常。
- [ ] 回滚命令经过文档确认。

## 明确不做

- 不新增 MES 菜单和业务页面。
- 不新增用户登录。
- 不新增数据库。
- 不新增 MQTT。
- 不新增 Docker/K3s。
- 不新增真实设备协议。
- 不新增 AI 推理。

## 输出要求

Codex APP 完成后应输出：

1. 实际改动清单。
2. 本地验证结果。
3. CI 验证结果。
4. 设备端操作步骤。
5. 风险与遗留问题。
6. 下一阶段建议。
