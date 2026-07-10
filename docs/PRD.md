# PRD：OrangeCore ARM64 TextMode Kiosk MVP

## 1. 背景

OrangeCore 后续会在 ARM64 嵌入式设备上运行工位终端、设备看板、边缘网关配置界面和现场调试界面。当前阶段需要验证一个最小闭环：设备不进入完整桌面 GUI，而是从 text mode 启动后直接进入 Chromium Kiosk 页面。

## 2. 项目名称

- 英文名：OrangeCore ARM64 TextMode Kiosk MVP
- 目录名：`oc-arm64-kiosk-mvp`
- 阶段名：Phase 0 - TextMode Kiosk Boot MVP

## 3. 目标用户

- 内部研发工程师
- 现场部署工程师
- 后续工业终端/边缘网关项目负责人

## 4. 核心目标

1. ARM64 Linux 设备默认启动到 `multi-user.target`。
2. 不启动完整桌面环境和 Display Manager。
3. 用 systemd 启动本地 Go Edge Service。
4. 用 systemd 启动最小 Xorg/xinit 会话。
5. 在 Xorg 中只运行 Chromium Kiosk。
6. Chromium 打开本地 `http://127.0.0.1:8080` 页面。
7. GitHub Actions 可生成 linux/arm64 打包产物。

## 5. 非目标

Phase 0 不做以下内容：

- 完整 MES 业务功能。
- 设备协议接入，如 Modbus、OPC UA、EtherCAT、串口等。
- 数据库、本地缓存、MQTT Broker。
- AI 视觉推理。
- OTA 升级。
- 权限系统和多租户系统。
- UI/UX 完整设计系统。

## 6. MVP 用户故事

### US-01：设备开机后自动进入界面

作为现场部署工程师，我希望 ARM64 设备上电后不出现桌面，而是直接显示 OrangeCore Kiosk 页面，从而让设备像专用工业终端一样工作。

验收标准：

- `systemctl get-default` 输出 `multi-user.target`。
- 重启后不出现 GNOME/KDE/LXDE 等桌面。
- 屏幕最终显示 OrangeCore Kiosk Demo。

### US-02：本地服务可被页面访问

作为研发工程师，我希望页面能调用本地 Edge API，从而确认 Chromium 与本地服务之间链路正常。

验收标准：

- `/api/health` 返回 `status: ok`。
- `/api/device/status` 返回 OS、架构、主机名、Kiosk URL。
- 页面能显示运行状态。

### US-03：服务异常后自动恢复

作为现场部署工程师，我希望 Edge 或 Kiosk 进程异常退出后 systemd 能自动拉起。

验收标准：

- `orangecore-edge.service` 设置 `Restart=always`。
- `orangecore-kiosk.service` 设置 `Restart=always`。
- 手动停止进程后，systemd 能自动恢复。

### US-04：CI 可打包 ARM64 产物

作为研发负责人，我希望 GitHub Actions 自动构建 Web 产物和 linux/arm64 Edge 二进制，便于后续分发到设备。

验收标准：

- CI 能运行 Web typecheck/build。
- CI 能运行 Go test。
- CI 能交叉编译 `orangecore-edge-linux-arm64`。
- CI 能生成 Ubuntu 24.04 ARM64 可直接安装的 `.deb`，并保留包含 binary、web、deploy、config、docs 的 tar.gz 包。
- 推送与 `package.json` 版本一致的 Tag 后，CI 自动创建 GitHub Release 并上传安装包。

## 7. 功能范围

| 模块 | 内容 | 阶段 |
|---|---|---|
| Web Demo | Kiosk 状态页、设备状态展示、验证清单 | Phase 0 |
| Edge Service | HTTP 服务、健康检查、设备信息 API、静态文件托管 | Phase 0 |
| systemd | Edge Service 与 Kiosk Service 模板 | Phase 0 |
| 设备脚本 | 依赖安装、text mode 配置、设备检查 | Phase 0 |
| CI | Web build、Go test、ARM64 package | Phase 0 |
| 设备协议 | Modbus/OPC UA/串口等 | Phase 1+ |
| 工业业务 | 工位报工、设备看板、质检等 | Phase 1+ |

## 8. 技术方案

### 8.1 前端

- Vue 3
- TypeScript
- Vite
- 单页 Kiosk Demo
- 通过 `/api/*` 调用本地 Edge Service

### 8.2 后端/边缘服务

- Go 标准库 HTTP 服务
- 无外部依赖
- 支持 linux/arm64 交叉编译
- 默认监听 `:8080`

### 8.3 设备启动

- systemd 默认目标：`multi-user.target`
- 禁用：`display-manager.service`
- Kiosk：`xinit + Chromium --kiosk`

## 9. 成功指标

Phase 0 成功后，项目应能回答以下问题：

1. ARM64 板子是否可以稳定从 text mode 进入 Chromium Kiosk？
2. 不启动完整桌面是否会影响触摸屏、字体、浏览器渲染？
3. Go Edge Service 是否适合做设备端本地服务？
4. Web 产物与 Edge 二进制能否通过 CI 打包分发？
5. 断电重启、服务异常、网络异常时是否能恢复？

## 10. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| Chromium 包名不同 | 设备安装失败 | 脚本同时检测 `chromium` 与 `chromium-browser` |
| GPU/显示驱动差异 | Kiosk 黑屏或性能差 | MVP UI 保持轻量，先验证 Xorg/xinit |
| 触摸屏输入权限不足 | 无法操作 | `kiosk` 用户加入 `input`、`video`、`render`、`audio` 组 |
| 中文字体缺失 | 中文显示异常 | 安装 `fonts-noto-cjk` |
| 误禁用桌面导致难回滚 | 现场排障困难 | 文档提供回滚命令，初期不删除桌面组件 |

## 11. 下一阶段建议

Phase 1 可以扩展为：

- 设备配置页面。
- 本地 SQLite 缓存。
- MQTT 云端同步。
- Modbus/串口模拟数据接入。
- 工位报工 Demo。
- 设备状态看板 Demo。
- OTA 与版本回滚机制。
