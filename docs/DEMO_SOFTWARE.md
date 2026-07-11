# Demo 软件说明

本项目的 Demo 软件包含两部分：

1. `apps/web`：Kiosk IO 调试台。
2. `apps/edge-go`：本地 Edge Service 与 N2161 IOController。

## 1. Web Demo

路径：

```text
apps/web
```

功能：

- 显示 Edge、SysV transport 和 N2161 模块状态。
- 显示 DO1-DO16 地址与共享内存命令状态。
- 支持白名单内单路控制、有限流水灯、停止和全部关闭。
- 面向 19 寸触控面板使用大尺寸 DO 卡片、图标按钮和短标签，主要操作不依赖 hover。
- 使用顺序轮询同步 DO 命令态并恢复服务端测试进度，不重叠请求；写入后只采用 Edge 回读值更新界面。
- 明确标记 `command_only`，不把软件回读作为物理反馈。

本地运行：

```bash
npm install
npm run dev:web
```

默认地址：

```text
http://127.0.0.1:5173
```

构建：

```bash
npm run build:web
```

输出：

```text
apps/web/dist
```

## 2. Edge Service

路径：

```text
apps/edge-go
```

功能：

- 健康检查 API。
- 设备状态 API。
- IO 状态与稳定 DO ID API。
- 共享内存 ABI/拓扑校验、严格地址白名单和串行控制。
- 有限流水灯状态机与全 OFF 收尾；HTTP 路径 `/api/io/chaser` 和状态字段 `chaser` 作为兼容接口保留。
- 静态文件托管。
- Web dist 缺失时显示诊断页面。

本地运行：

```bash
cd apps/edge-go
go run ./cmd/orangecore-edge --addr :8080 --web ../web/dist
```

API：

```bash
curl http://127.0.0.1:8080/api/health
curl http://127.0.0.1:8080/api/device/status
curl http://127.0.0.1:8080/api/io/status
```

在非 Linux/ARM64 开发机上，IO transport 预期显示 `unavailable`，但 Web、健康检查和降级界面仍可验证。不要在本地测试中模拟成物理反馈。

交叉编译：

```bash
npm run build:edge:arm64
```

输出：

```text
dist/orangecore-edge-linux-arm64
```

## 3. 设备端运行

生产设备上的最终运行路径：

```text
/opt/orangecore/bin/orangecore-edge
/opt/orangecore/web/index.html
/usr/local/bin/orangecore-kiosk-browser.sh
```

最终打开地址：

```text
http://127.0.0.1:8080
```

## 4. Demo 设计原则

- 保持轻量，优先验证启动链路。
- IO 写入默认 disabled，厂商 ABI 不匹配时 fail closed。
- 不执行或打包厂商 `ion/iolibn`。
- 不依赖外网。
- 不依赖数据库。
- 不依赖 MQTT。
- 不做完整 MES 业务。
- 可作为后续工位终端、设备看板、边缘配置器的起点。
