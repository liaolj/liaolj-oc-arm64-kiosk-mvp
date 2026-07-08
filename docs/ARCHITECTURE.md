# 架构说明：ARM64 TextMode Kiosk MVP

## 1. 总体架构

```text
开机
  ↓
systemd multi-user.target
  ↓
orangecore-edge.service
  ↓
orangecore-kiosk.service
  ↓
xinit / Xorg :0 on vt1
  ↓
Chromium --kiosk http://127.0.0.1:8080
  ↓
OrangeCore Web Demo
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

网页用于显示状态、配置参数、触发业务操作。实时控制、设备通信、安全互锁不放在网页层。

### 2.3 Edge Service 是本地能力入口

Go Edge Service 是 Chromium 与设备能力之间的本地服务层。Phase 0 只提供健康检查与设备状态，后续可扩展：

- 本地配置文件
- SQLite
- MQTT
- Modbus/串口/OPC UA 适配器
- AI 推理结果展示接口

## 3. 进程关系

```text
systemd
  ├─ orangecore-edge.service
  │    └─ /opt/orangecore/bin/orangecore-edge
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
  └─ docs/

/usr/local/bin/orangecore-kiosk-browser.sh
/etc/systemd/system/orangecore-edge.service
/etc/systemd/system/orangecore-kiosk.service
```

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
  "version": "0.1.0",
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

## 7. 后续扩展点

```text
Phase 1：设备配置与本地缓存
Phase 2：接入 MQTT 与云端 MES
Phase 3：接入设备协议模拟器
Phase 4：接入真实设备协议
Phase 5：接入 AI 视觉推理结果
```

## 8. 关键边界

- 不在 Chromium 中直接访问硬件设备。
- 不在 Web 前端中写实时控制逻辑。
- 不在 Phase 0 引入复杂数据库和消息队列。
- 设备上的生产服务必须由 systemd 托管。
- 回滚路径必须保留：可以重新启用 `graphical.target` 与 `display-manager.service`。
