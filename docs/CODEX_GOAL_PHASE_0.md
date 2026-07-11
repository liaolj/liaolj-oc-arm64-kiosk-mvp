# Codex Goal：Phase 0.3 - ARM64 TextMode Kiosk + N2161 DO Test

## Goal 名称

Phase 0.3：ARM64 TextMode Kiosk + N2161 DO Test

## 背景

当前仓库已完成 TextMode Kiosk 启动闭环。本阶段在保留该闭环的基础上，增加 GUI 到 BL237 N2161 16 路 DO 的最小安全控制路径。

## 目标

完成一个可构建、可部署、可验证的最小闭环：

```text
systemd multi-user.target
  → orangecore-edge.service
  → orangecore-kiosk.service
  → xinit/Xorg
  → Chromium Kiosk
  → http://127.0.0.1:8080
  → Edge IOController
  → SysV SHM / iolibn / N2161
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
- 能显示 16 路 DO 单独控制和流水灯测试。
- 能在 19 寸、1920x1080 触控面板上以大卡片和图标完成主操作，不依赖 hover。
- DO 卡片和流水灯进度以 `/api/io/status` 回读为准，写入期间不做乐观更新。
- 能在 1024px 以上屏幕全屏显示。
- 构建命令可通过。

### T3：Go Edge Service

- 提供 `/api/health`。
- 提供 `/api/device/status`。
- 托管 Web 静态文件。
- Web dist 缺失时提供诊断页。
- 支持 linux/arm64 交叉编译。
- 提供 `/api/io/status`、单路、流水灯、停止和全 OFF API；后端继续保留 `/api/io/chaser` 与 `chaser` 兼容名。
- 严格校验共享内存 ABI、N2161 拓扑和 `1000-1015` 白名单。
- 禁用状态只读，所有写操作串行。

### T4：设备启动配置

- systemd edge service 模板存在。
- systemd kiosk service 模板存在。
- Kiosk 启动脚本存在。
- 设备安装脚本存在。
- 设备检查脚本存在。
- 禁用桌面和回滚路径有文档。
- Edge 保持 host IPC namespace、`After=iolibn.service`，且不 `Requires` 厂商 unit。

### T5：CI 打包

- GitHub Actions 能执行 Web build。
- GitHub Actions 能执行 Go test。
- GitHub Actions 能生成 linux/arm64 二进制。
- GitHub Actions 能打包产物。
- CI 能运行 ABI 契约测试，并以 `CGO_ENABLED=0` 编译 linux/arm64。

### T6：文档一致性

- README 与实际目录一致。
- PRD 与实现范围一致。
- ARM64 设备配置手册与脚本一致。
- Codex APP 初始化说明可直接作为后续 Prompt 使用。
- IO API、ABI、安全边界、现场验收和回滚文档一致。

### T7：N2161 现场验证

- 安装后默认 `ORANGECORE_IO_ENABLED=false`。
- 默认 disabled 下 `/api/io/status` 可读且 transport 为 `sysv-shm/ready`。
- 安全测试负载上完成逐路 ON/OFF 与 3 轮、500 ms 流水灯。
- 验证停止、刷新、Edge 重启后最终全 OFF，并由人工记录物理结果。

## 验证命令

开发机验证：

```bash
npm ci
npm run verify
```

拆分验证：

```bash
npm run typecheck:web
npm run test:web
npm run build:web
npm run test:edge
npm run build:edge:arm64
```

设备端验证：

```bash
VERSION=0.3.1
sudo apt install "./orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb"
sudo reboot
sudo orangecore-kiosk-check
```

## 结束条件

满足以下条件后，Phase 0 可标记完成：

- [x] 本地 Web typecheck 通过。
- [x] 本地 Web build 通过。
- [x] 本地 Go test 通过。Codex 执行环境使用 `PATH="/Users/tuanwa/.local/go/bin:$PATH"` 找到 Go。
- [x] linux/arm64 交叉编译通过。Codex 执行环境使用 `PATH="/Users/tuanwa/.local/go/bin:$PATH"` 找到 Go。
- [x] CI 工作流存在且逻辑完整，已使用 `npm ci`、Web build、Go test、linux/arm64 package 三阶段。
- [x] 本地 ARM64 package 可生成 `.deb`、tar.gz 和 SHA-256 校验文件。
- [x] 推送同版本 Tag 时，CI 会创建 GitHub Release 并上传安装包。
- [x] `setup-textmode-kiosk.sh` 生产模式下对缺失 Edge/Web 构建产物硬失败。
- [x] `orangecore-kiosk-browser.sh` 启动 Chromium 前等待 `/api/health` 就绪。
- [x] Web Demo 在 `1280x720` 与 `1024x768` 视口下浏览器渲染可完整显示。
- [x] 设备端验收证据采集脚本存在，可生成 `/opt/orangecore/docs/acceptance-evidence-*.md`。
- [ ] ARM64 设备重启后不进入桌面。
- [ ] ARM64 设备自动显示 Kiosk 页面。
- [ ] `/api/health` 返回正常。
- [ ] 回滚命令经过文档确认。
- [ ] IO disabled 零写入预检通过。
- [ ] 逐路与流水灯物理验收通过。

## 本轮本地执行记录

已通过：

```bash
npm ci
npm run typecheck:web
npm run build:web
bash -n deploy/scripts/orangecore-kiosk-browser.sh scripts/arm64/install-device-deps.sh scripts/arm64/setup-textmode-kiosk.sh scripts/arm64/check-device.sh
bash -n scripts/arm64/collect-acceptance-evidence.sh scripts/package-arm64.sh
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run test:edge
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run build:edge:arm64
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run verify
curl -fsS http://127.0.0.1:18080/api/health
curl -fsS http://127.0.0.1:18080/api/device/status
file dist/orangecore-edge-linux-arm64
docker run --rm -v "$PWD:/workspace" -w /workspace ubuntu:24.04 dpkg-deb --info dist/orangecore-arm64-kiosk-mvp_0.3.1_arm64.deb
tar -tzf dist/orangecore-arm64-kiosk-mvp-linux-arm64-v0.3.1.tar.gz | head
```

说明：`go --version` 不是 Go CLI 的合法参数，正确命令是 `go version`。当前交互式 shell 中 `which go` 指向 `/Users/tuanwa/.local/go/bin/go`，Codex 执行环境未自动带上该路径，所以验证命令显式补充了 `PATH`。

浏览器渲染检查使用本机 Google Chrome/Playwright 访问本地 Edge Service，已确认 `1280x720` 与 `1024x768` 视口没有关键内容裁切。

## 明确不做

- 不新增 MES 菜单和业务页面。
- 不新增用户登录。
- 不新增数据库。
- 不新增 MQTT。
- 不新增 Docker/K3s。
- 不新增 DI/AI/AO 或任意地址设备协议。
- 不新增 AI 推理。

## 输出要求

Codex APP 完成后应输出：

1. 实际改动清单。
2. 本地验证结果。
3. CI 验证结果。
4. 设备端操作步骤。
5. 风险与遗留问题。
6. 下一阶段建议。
