# GitHub CI 打包说明

本项目的 CI 目标不是部署到云端，而是生成可复制到 ARM64 嵌入式设备的 MVP 包。

## 1. CI 工作流

文件：

```text
.github/workflows/ci.yml
```

触发：

- push 到 `main`
- pull request 到 `main`
- 手动 `workflow_dispatch`

## 2. CI 阶段

### 2.1 Web Build

执行：

```bash
npm ci
npm run typecheck:web
npm run build:web
```

输出：

```text
apps/web/dist/
```

### 2.2 Go Test

执行：

```bash
cd apps/edge-go
go test ./...
```

### 2.3 ARM64 Package

执行：

```bash
npm run build:edge:arm64
npm run package:arm64
```

等价的 Go 原生命令为：

```bash
cd apps/edge-go
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o ../../dist/orangecore-edge-linux-arm64 ./cmd/orangecore-edge
```

打包内容：

```text
orangecore-arm64-kiosk-mvp/
  ├─ bin/orangecore-edge
  ├─ web/
  ├─ config/device.example.yaml
  ├─ deploy/
  ├─ scripts/arm64/
  └─ docs/
```

其中 `scripts/arm64/collect-acceptance-evidence.sh` 用于设备重启后收集验收证据，便于把真实 ARM64 结果回传到仓库文档。

最终 Artifact 名称带版本号，版本号来自根目录 `package.json`：

```text
orangecore-arm64-kiosk-mvp-linux-arm64-v<version>
```

Artifact 内的部署包文件名同样带版本号，例如当前版本为 `0.1.0` 时：

```text
orangecore-arm64-kiosk-mvp-linux-arm64-v0.1.0.tar.gz
```

`npm run package:arm64` 使用 `scripts/package-arm64.sh` 组装本地与 CI 共用的目录结构。该脚本只负责打包，执行前需要先完成 `npm run build:web` 和 `npm run build:edge:arm64`。

## 3. 设备端使用 Artifact

在 ARM64 设备上解压：

```bash
VERSION=0.1.0
tar -xzf "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.tar.gz"
cd orangecore-arm64-kiosk-mvp
sudo bash scripts/arm64/install-device-deps.sh
sudo bash scripts/arm64/setup-textmode-kiosk.sh
sudo reboot
```

`setup-textmode-kiosk.sh` 支持两种目录布局：

- CI Artifact 布局：`bin/orangecore-edge` 与 `web/index.html`
- 源码构建布局：`dist/orangecore-edge-linux-arm64` 与 `apps/web/dist/index.html`

生产模式下，缺少上述 Edge 二进制或 Web `index.html` 会直接失败，不会启用不可运行服务。仅排查 Edge 服务诊断页时，才使用：

```bash
sudo bash scripts/arm64/setup-textmode-kiosk.sh --diagnostic-allow-missing-web
```

在 CI Artifact 部署场景下，不需要在设备端重新运行 `npm install`、`npm run build:web` 或 Go 编译命令。

## 4. 当前限制

- CI 不会真实验证 ARM64 显示驱动、Chromium Kiosk 和触摸输入。
- CI 只验证可构建、可打包。
- 设备端 systemd 验证必须在真实 ARM64 板子上完成。

## 5. 后续增强

后续可以增加：

- QEMU smoke test。
- ShellCheck。
- systemd-analyze verify。
- Release 自动上传。
- OTA 包签名。
- 多设备型号矩阵构建。
