# 架构说明：ARM64 TextMode Kiosk MVP

## 1. 总体架构

```text
开机
  ↓
systemd multi-user.target
  ↓
orangecore-edge.service
  ├─ HTTP API + Web 静态文件
  └─ IOController -> SysV SHM -> iolibn -> N2161 DO_PNP

orangecore-kiosk.service
  -> xinit / Xorg :0 on vt1
  -> Chromium --kiosk http://127.0.0.1:8080
  -> OrangeCore IO 调试台
```

## 2. 关键设计原则

### 2.1 去桌面化，不是去图形化

本项目不是完全删除图形能力，而是不启动完整桌面环境。Kiosk 仍需要一个最小显示层：

- Xorg
- xinit
- Chromium

不需要：

- GNOME/KDE/LXDE 桌面
- Display Manager 登录器
- 文件管理器
- 任务栏、Dock、桌面菜单

### 2.2 网页只负责人机交互

网页用于显示状态、选择已授权通道和触发有限测试。共享内存、地址映射、并发串行化和流水灯状态机全部放在 Edge；安全互锁和急停仍在系统外部。

Kiosk 交互面向 19 寸触控面板，按“大号 Pad”使用方式设计：主要操作使用大尺寸卡片和图标按钮，减少说明文字，不依赖 hover；状态、操作和故障反馈必须在正常触控距离内一眼可辨。页面使用顺序轮询读取 `/api/io/status`，写操作只在 Edge 回读成功后更新卡片，不在浏览器中推测 IO 状态。

### 2.3 Edge Service 是本地能力入口

Go Edge Service 是 Chromium 与设备能力之间的本地服务层。`0.3.1` 提供健康检查、设备状态和 N2161 DO 控制：

- 稳定的 `do-01` 至 `do-16` HTTP 资源
- 地址白名单、ABI 和拓扑校验
- 串行写队列与有限流水灯状态机
- segment 失效检测、重新附加和降级状态

### 2.4 厂商驱动保持独立

系统镜像负责安装并启动 `/usr/sbin/iolibn`。OrangeCore 直接附加其 SysV shared memory，但不执行 `/usr/sbin/ion`，不管理厂商 binary/unit，也不把 `bl237/ion` 源码加入安装包。

Edge unit 只对 `iolibn.service` 设置 `After=`，不对厂商 unit 设置 `Requires=` 或 `Wants=`。因此厂商服务缺失或失败时，Edge 与 Kiosk 仍保持运行，IO API 返回降级状态。

## 3. 进程关系

```text
systemd
  ├─ iolibn.service
  │    └─ /usr/sbin/iolibn -> SysV SHM
  │
  ├─ orangecore-edge.service
  │    └─ /opt/orangecore/bin/orangecore-edge -> SHM attach
  │
  └─ orangecore-kiosk.service
       └─ xinit
            └─ Xorg :0 vt1
            └─ chromium --kiosk http://127.0.0.1:8080
```

## 4. 目录约定

### 4.1 开发目录

```text
apps/web        前端 Demo
apps/edge-go    Go Edge Service
deploy/systemd  systemd 单元模板
deploy/scripts 设备端脚本模板
scripts/arm64   设备安装与检查脚本
config          配置样例
docs            文档
```

### 4.2 设备目录

```text
/opt/orangecore/
  ├─ bin/orangecore-edge
  ├─ web/
  ├─ config/device.yaml
  ├─ config/io.env.example
  ├─ config/io.env          # 现场显式创建，不属于安装包
  └─ docs/

/usr/local/bin/orangecore-kiosk-browser.sh
/lib/systemd/system/orangecore-edge.service
/lib/systemd/system/orangecore-kiosk.service
```

厂商文件 `/usr/sbin/ion`、`/usr/sbin/iolibn` 和 `/etc/systemd/system/iolibn.service` 不属于 OrangeCore 包。

## 5. 网络与端口

Phase 0 默认只使用本地端口：

| 服务 | 地址 | 用途 |
|---|---|---|
| Edge Service | `127.0.0.1:8080` / `:8080` | API + 静态 Web |
| Web Dev Server | `0.0.0.0:5173` | 本地开发调试 |

生产设备中 Chromium 打开：

```text
http://127.0.0.1:8080
```

## 6. API

### GET `/api/health`

返回：

```json
{
  "status": "ok",
  "service": "orangecore-edge",
  "version": "0.3.1",
  "uptimeSeconds": 12,
  "startedAt": "2026-07-08T10:00:00Z"
}
```

### GET `/api/device/status`

返回：

```json
{
  "hostname": "rk3588-dev",
  "os": "linux",
  "arch": "arm64",
  "displayMode": "text-mode-kiosk",
  "kioskUrl": "http://127.0.0.1:8080",
  "edgeAddress": ":8080"
}
```

### IO API

| 方法 | 路径 | 用途 |
|---|---|---|
| `GET` | `/api/io/status` | 读取 transport、命令状态和流水灯进度 |
| `PUT` | `/api/io/outputs/{id}` | 控制一个稳定 DO ID |
| `POST` | `/api/io/chaser` | 启动有限轮次流水灯 |
| `DELETE` | `/api/io/chaser` | 停止并全 OFF |
| `POST` | `/api/io/all-off` | 取消测试并把允许通道写为 `0` |

完整请求、错误码和 ABI 契约见 `docs/IO_CONTROL.md`。用户界面统一使用“流水灯测试”；`/api/io/chaser`、状态字段 `chaser` 和错误码 `chaser_running` 是为既有客户端保留的内部兼容名，不在本阶段做破坏性改名。写接口仅接受 loopback/localhost `Host`，校验同源 `Origin`，并要求带请求体的危险操作使用 JSON；这属于 localhost 防护，不替代用户鉴权。

## 7. 共享内存与执行流

```text
请求进入
  -> 校验 IO enabled
  -> 校验 transport state=ready
  -> 校验 stable ID 与配置白名单
  -> 在 IOController 单一控制锁内执行
  -> 验证当前 shmid/ABI/拓扑
  -> 原子更新对齐的 uint32 command
  -> 回读 command_only 状态
  -> 返回 GUI
```

禁用状态可以只读附加，以便区分“人为禁止写入”和“驱动不可用”。读取不完整时 API 返回 `commandValue:null`，GUI 显示 `UNKNOWN`，不能用布尔零值伪装成 OFF。GUI 按顺序轮询完整状态，单路写入后使用同一控制事务的回读值更新界面，流水灯运行期间则以服务端进度和各路 `commandValue` 刷新卡片；刷新页面后继续从 Edge 恢复，不用浏览器本地状态覆盖设备命令态。IO enabled 时后台 monitor 独立于 GUI 轮询检测 peer/generation 恢复，先全 OFF，再允许新的控制任务；既有流水灯不能跨 control epoch 继续。

Edge 必须留在宿主 IPC namespace，不能被通用 hardening 改成 `PrivateIPC=true`。当前现场 systemd 245 不识别该 directive，unit 依赖默认 host namespace，验收脚本直接比较 Edge 与 `iolibn` 的 namespace inode。后续若增加 syscall filter，必须允许 `shmget`、`shmat`、`shmdt`、`shmctl`。

共享内存契约固定为 ARM64 little-endian、429792-byte segment、33 个 13024-byte node、3220-byte sub structure，以及 N2161/DO_PNP/1000-1015 拓扑。任何变化都进入 `abi_mismatch`，不尝试猜测新布局。

## 8. 后续扩展点

```text
Phase 1：设备配置与本地缓存
Phase 2：接入 MQTT 与云端 MES
Phase 3：接入设备协议模拟器
Phase 4：接入真实设备协议
Phase 5：接入 AI 视觉推理结果
```

## 9. 关键边界

- 不在 Chromium 中直接访问硬件设备。
- 不在 Web 前端中写实时控制逻辑。
- 不接受前端提供的原始地址、slot、key 或共享内存偏移。
- 不把命令回读描述成物理电气反馈。
- 不以 root 运行 Edge，不通过 IPC capability 绕过厂商 segment 权限。
- 不自动执行 `ipcrm`、重启 `iolibn` 或修改厂商 unit。
- IO enabled 期间不允许 `ion set` 或其他进程并发写同一 segment；进程内互斥锁无法约束外部 writer。
- 不在 Phase 0 引入复杂数据库和消息队列。
- 设备上的生产服务必须由 systemd 托管。
- 回滚路径必须保留：可以重新启用 `graphical.target` 与 `display-manager.service`。
