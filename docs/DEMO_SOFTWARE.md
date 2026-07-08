# Demo 软件说明

本项目的 Demo 软件包含两部分：

1. `apps/web`：Kiosk 前端状态页。
2. `apps/edge-go`：本地 Edge Service。

## 1. Web Demo

路径：

```text
apps/web
```

功能：

- 显示 OrangeCore ARM64 Kiosk MVP 标题。
- 显示 Edge Service 连接状态。
- 显示设备架构、OS、主机名、运行时间。
- 显示 Phase 0 验证清单。
- 每 5 秒刷新一次 Edge API 状态。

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
```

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
- 不依赖外网。
- 不依赖数据库。
- 不依赖 MQTT。
- 不做完整 MES 业务。
- 可作为后续工位终端、设备看板、边缘配置器的起点。
