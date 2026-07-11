# PRD：OrangeCore ARM64 TextMode Kiosk MVP

## 1. 背景

OrangeCore 后续会在 ARM64 嵌入式设备上运行工位终端、设备看板、边缘网关配置界面和现场调试界面。当前阶段先完成 text mode Kiosk 闭环，再验证 GUI 经本地 Edge Service 控制 BL237 N2161 16 路数字输出的最小安全链路。

## 2. 项目名称

- 英文名：OrangeCore ARM64 TextMode Kiosk MVP
- 目录名：`oc-arm64-kiosk-mvp`
- 阶段名：Phase 0.3 - TextMode Kiosk + N2161 DO Test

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
7. GUI 支持 DO1-DO16 单路控制和有限轮次流水灯测试。
8. IO 写入默认关闭，只有 ABI、拓扑、白名单和现场安全条件同时满足时才可启用。
9. GitHub Actions 可生成纯 Go linux/arm64 打包产物。
10. GUI 适合 19 寸触控面板上的近距离操作，主流程以大尺寸卡片和图标完成，并与 Edge 回读的 IO 命令态保持同步。

## 5. 非目标

Phase 0 不做以下内容：

- 完整 MES 业务功能。
- DI、AI、AO，以及 Modbus、OPC UA、EtherCAT、串口等其他设备协议。
- 数据库、本地缓存、MQTT Broker。
- AI 视觉推理。
- OTA 升级。
- 权限系统和多租户系统。
- UI/UX 完整设计系统。
- 硬件急停、安全 PLC、电气联锁或物理输出反馈。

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
- CI 能在 Ubuntu 24.04 环境生成 ARM64 可直接安装的 `.deb`，并保留包含 binary、web、deploy、config、docs 的 tar.gz 包。
- 推送与 `package.json` 版本一致的 Tag 后，CI 自动创建 GitHub Release 并上传安装包。

### US-05：单独控制数字输出

作为现场调试工程师，我希望在 GUI 中单独控制 N2161 的任意已授权 DO，以便核对接线和负载动作。

验收标准：

- 页面稳定显示 DO1-DO16、地址和命令状态。
- 只接受 `do-01` 至 `do-16`，后端不接受任意地址或共享内存偏移。
- 请求期间不做乐观更新，返回结果明确标记为 `command_only`。
- 页面顺序轮询 `/api/io/status`；写入后以 Edge 回读的 `commandValue` 更新 DO 卡片，页面刷新后重新恢复完整命令态。
- IO disabled、驱动不可用或 ABI 不兼容时拒绝写入，但 Kiosk 继续运行。
- transport 不可读时命令值显示为 UNKNOWN，不得用 OFF 代替未知状态。

### US-06：执行有限流水灯测试

作为现场调试工程师，我希望按顺序点亮选定 DO，以便快速验证通道顺序和输出一致性。

验收标准：

- 支持 250-2000 ms 间隔和 1-20 轮，不支持无限循环。
- 每一步先关闭上一通道，再开启下一通道；在 OrangeCore 为唯一 writer 时，任意时刻最多命令一路 ON。
- 停止、完成、失败、驱动恢复和 Edge 正常退出时执行全 OFF。
- 流水灯运行期间，DO 卡片和当前通道随服务端命令态更新；刷新 GUI 不终止服务端测试，页面能恢复当前进度。

### US-07：在 19 寸触控面板上快速操作

作为现场操作人员，我希望像使用大尺寸 Pad 一样直接点击卡片完成控制，不需要阅读长段文字或精确瞄准小控件。

验收标准：

- 单路控制和流水灯测试使用清晰分区；16 路 DO 采用稳定卡片网格，布局切换不会造成控件跳动。
- 主要触控目标不小于 `56px`，相邻操作留有足够间距，不依赖鼠标 hover 才能理解或执行。
- 常用动作优先使用通用图标和状态色；图标按钮保留可访问名称，关键安全动作同时保留短文字。
- 1920x1080 的 19 寸触控屏上无需缩放即可完成全部主流程，并兼容 1024x768 的设备视口。

## 7. 功能范围

| 模块 | 内容 | 阶段 |
|---|---|---|
| Web Demo | 触控 IO 调试台、单路控制、流水灯、降级状态 | Phase 0.3 |
| Edge Service | HTTP、静态文件、IO 白名单与状态机、SysV SHM 适配器 | Phase 0.3 |
| systemd | Edge Service 与 Kiosk Service 模板 | Phase 0 |
| 设备脚本 | text mode、只读 IO 预检、验收证据与回滚 | Phase 0.3 |
| CI | Web build、Go/ABI test、纯 Go ARM64 package | Phase 0.3 |
| 其他设备协议 | DI/AI/AO、Modbus/OPC UA/串口等 | Phase 1+ |
| 工业业务 | 工位报工、设备看板、质检等 | Phase 1+ |

## 8. 技术方案

### 8.1 前端

- Vue 3
- TypeScript
- Vite
- 单页 Kiosk Demo
- 通过 `/api/*` 调用本地 Edge Service
- IO 调试台采用“单路控制”和“流水灯测试”两个视图
- 面向 19 寸触控屏使用扁平卡片网格、大图标和短标签，主操作触控目标不小于 `56px`
- 使用顺序轮询保持 DO 卡片、流水灯进度与 Edge 命令态同步；不做乐观更新，不把未知值显示为 OFF

### 8.2 后端/边缘服务

- Go 标准库 HTTP 服务
- 仅使用 `golang.org/x/sys/unix` 访问 Linux SysV IPC，不链接厂商库或 C runtime
- 支持 linux/arm64 交叉编译
- 默认监听 `:8080`
- 直接附加 `iolibn` 创建的 SysV shared memory，不执行厂商 CLI
- 所有写操作串行化，并严格限制为 N2161 的 `1000-1015`

### 8.3 设备启动

- systemd 默认目标：`multi-user.target`
- 禁用：`display-manager.service`
- Kiosk：`xinit + Chromium --kiosk`
- Edge：`After=iolibn.service`，无 `Requires=`，保持 host IPC namespace
- IO 配置：可选 `/opt/orangecore/config/io.env`，安装后默认 disabled

## 9. 成功指标

Phase 0 成功后，项目应能回答以下问题：

1. ARM64 板子是否可以稳定从 text mode 进入 Chromium Kiosk？
2. 不启动完整桌面是否会影响触摸屏、字体、浏览器渲染？
3. Go Edge Service 是否适合做设备端本地服务？
4. Web 产物与 Edge 二进制能否通过 CI 打包分发？
5. 断电重启、服务异常、网络异常时是否能恢复？
6. 直接共享内存 ABI 不匹配或 segment 重建时是否能 fail closed？
7. 单路与流水灯命令是否能在安全测试负载上稳定执行并最终全 OFF？
8. 19 寸触控面板上是否能用少量步骤完成控制，并清楚辨认当前命令态？

## 10. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| Chromium 包名不同 | 设备安装失败 | 脚本同时检测 `chromium` 与 `chromium-browser` |
| GPU/显示驱动差异 | Kiosk 黑屏或性能差 | MVP UI 保持轻量，先验证 Xorg/xinit |
| 触摸屏输入权限不足 | 无法操作 | `kiosk` 用户加入 `input`、`video`、`render`、`audio` 组 |
| 中文字体缺失 | 中文显示异常 | 安装 `fonts-noto-cjk` |
| 误禁用桌面导致难回滚 | 现场排障困难 | 文档提供回滚命令，初期不删除桌面组件 |
| 厂商共享内存 ABI 变化 | 错误读写未知内存 | 固定 ABI 契约并校验 size、拓扑、模块和地址，异常时禁止写入 |
| SysV segment 为 `0666` | 其他本地进程可写 IO | 设备保持专用边界，不运行不受信任程序，推动厂商提供分组权限 |
| 软件状态被误认为物理反馈 | 错判负载安全状态 | GUI 固定标记 `command_only`，必须人工或独立电气反馈验收 |
| Edge 被强杀或设备掉电 | 无法保证全 OFF | 软件全 OFF 仅尽力而为，安全回路和急停在系统外实现 |

## 11. 下一阶段建议

Phase 1 可以扩展为：

- 本地 SQLite 缓存。
- MQTT 云端同步。
- Modbus/串口模拟数据接入。
- 工位报工 Demo。
- 设备状态看板 Demo。
- OTA 与版本回滚机制。
