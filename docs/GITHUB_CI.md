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
npm run test:web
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
go test ./... -run '^TestIOLibNABIContract$' -count=1
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build ./...
```

ABI 契约测试固定校验 BL237 v1 shared-memory layout、边界和 N2161 拓扑解析。ARM64 构建显式关闭 CGO，确保产物不依赖设备端 libc 或厂商动态库。

### 2.3 ARM64 Install Package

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
  ├─ config/io.env.example
  ├─ deploy/
  ├─ scripts/arm64/
  └─ docs/
```

其中 `scripts/arm64/collect-acceptance-evidence.sh` 用于设备重启后收集验收证据，便于把真实 ARM64 结果回传到仓库文档。

CI 同时生成三类交付文件，版本号来自根目录 `package.json`：

```text
orangecore-arm64-kiosk-mvp_<version>_arm64.deb
orangecore-arm64-kiosk-mvp-linux-arm64-v<version>.tar.gz
orangecore-arm64-kiosk-mvp-linux-arm64-v<version>.sha256
```

当前版本为 `0.3.1` 时：

```text
orangecore-arm64-kiosk-mvp_0.3.1_arm64.deb
orangecore-arm64-kiosk-mvp-linux-arm64-v0.3.1.tar.gz
orangecore-arm64-kiosk-mvp-linux-arm64-v0.3.1.sha256
```

`.deb` 是 ARM64 Linux 的主安装包，CI 在 Ubuntu 24.04 环境组装和检查；`.tar.gz` 保留为调试和手动恢复路径。`npm run package:arm64` 会构建两种包并生成校验文件，执行前需要先完成 `npm run build:web` 和 `npm run build:edge:arm64`。

## 3. 设备端直接安装

从 GitHub Release 下载 `.deb` 后，在 ARM64 设备上执行：

```bash
VERSION=0.3.1
grep "orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb" \
  "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.sha256" | sha256sum -c -
sudo apt install "./orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb"
sudo reboot
sudo orangecore-kiosk-check
```

必须使用 `apt install ./...deb`，不要只用 `dpkg -i`，因为 `apt` 会同时解析并安装 Xorg、xinit、字体等系统依赖。安装包会：

- 安装 Edge 二进制、Web 静态资源、systemd units 和验收命令。
- 创建非 root 的 `orangecore` 与 `kiosk` 用户。
- 禁用 Display Manager，设置 `multi-user.target`。
- 启用 `orangecore-edge.service` 与 `orangecore-kiosk.service`。
- 保留设备已有的 `/opt/orangecore/config/device.yaml`，升级时不覆盖。
- 安装 `io.env.example`，但不创建有效 `io.env`，IO 写入默认 disabled。
- 不包含、不覆盖、不重启厂商 `ion`、`iolibn` 或 `iolibn.service`。

Ubuntu 的 Chromium 可能由系统以 Snap 形式提供。CI 安装包将浏览器声明为推荐依赖；安装后必须确认：

```bash
command -v chromium || command -v chromium-browser
```

设备端不需要 Node.js、npm 或 Go。

## 4. Tag 与 GitHub Release

推送 Tag 时，CI 会先校验 Tag 与 `package.json` 版本一致。以下两种 Tag 都可用于版本 `0.3.1`：

```text
0.3.1
v0.3.1
```

校验、构建和打包全部成功后，`Publish GitHub Release` job 会创建 GitHub Release。Release 页面将显示该 Tag，并包含 `.deb`、`.tar.gz` 和 `.sha256` 三个可下载文件。普通 `main` push 只生成 Actions Artifact，不创建 Release。

推荐发布顺序：

```bash
npm run verify
git tag -a 0.3.1 -m "OrangeCore ARM64 Kiosk 0.3.1"
git push origin main
git push origin 0.3.1
```

## 5. 当前限制

- CI 不会真实验证 ARM64 显示驱动、Chromium Kiosk 和触摸输入。
- CI 只验证 ABI fixture、纯 Go ARM64 构建、包结构和静态安全边界，不附加真实 SysV segment。
- CI 不执行任何 DO 写入，也不把 command state 当作物理反馈。
- 设备端 systemd 验证必须在真实 ARM64 板子上完成。

## 6. 后续增强

后续可以增加：

- QEMU smoke test。
- ShellCheck。
- systemd-analyze verify。
- OTA 包签名。
- 多设备型号矩阵构建。
