# ARM64 设备端部署手册

本手册用于把 OrangeCore ARM64 TextMode Kiosk MVP 部署到真实 ARM64 嵌入式 Linux 设备，并完成最小验收闭环。

Phase 0 只验证：text mode 启动、systemd 托管 Edge Service、xinit/Xorg 拉起 Chromium Kiosk、本机页面可见。不要在本阶段引入数据库、MQTT、Docker、OTA 或完整 MES 业务。

## 1. 适用环境

推荐环境：

- Debian / Ubuntu / Rockchip Debian / Armbian 类系统
- systemd
- ARM64 / aarch64
- HDMI 或 MIPI/DSI 屏幕
- 已有 GUI 系统也可以，但本项目会禁用 Display Manager，而不是删除桌面环境

设备端不需要 Node.js、npm 或 Go。生产部署只使用 GitHub Actions 打包出的版本化 Artifact，设备端不执行前端构建或 Go 编译。

## 2. 部署结果台账

部署完成后的目标状态：

| 项目 | 目标值 |
|---|---|
| 项目目录 | `/opt/orangecore` |
| Edge 二进制 | `/opt/orangecore/bin/orangecore-edge` |
| Web 静态文件 | `/opt/orangecore/web/index.html` |
| Edge 用户 | `orangecore`，非登录系统用户 |
| Kiosk 用户 | `kiosk`，非 root 用户 |
| Edge 监听 | `127.0.0.1:8080` |
| 默认 target | `multi-user.target` |
| Edge service | `orangecore-edge.service` |
| Kiosk service | `orangecore-kiosk.service` |
| Kiosk URL | `http://127.0.0.1:8080` |
| 验收证据 | `/opt/orangecore/docs/acceptance-evidence-*.md` |

目标服务状态：

```bash
systemctl get-default
systemctl is-active orangecore-edge.service
systemctl is-active orangecore-kiosk.service
```

期望输出：

```text
multi-user.target
active
active
```

屏幕目标：

```text
不进入完整桌面
直接显示 OrangeCore ARM64 Kiosk MVP 页面
```

## 3. 部署流程总览

```mermaid
flowchart TD
  A["GitHub Actions 生成 ARM64 Artifact"] --> B["下载 tar.gz 到 ARM64 设备"]
  B --> C["设备端解压 CI 部署包"]
  C --> D["安装 Xorg/xinit/Chromium 依赖"]
  D --> E["运行 setup-textmode-kiosk.sh"]
  E --> F["重启设备"]
  F --> G["执行 check-device.sh"]
  G --> H["执行 collect-acceptance-evidence.sh"]
  H --> I["人工填写屏幕目视验收结果"]
```

## 4. 部署前安全检查

禁用 Display Manager 后，如果 Kiosk 黑屏，需要有恢复通道。部署前至少确认一种方式可用：

- SSH 可以登录设备。
- 串口控制台可用。
- 已知 root/sudo 密码。
- 可以物理接键盘切换 TTY。
- 可以重刷系统镜像。

设备端预检命令：

```bash
uname -m
cat /etc/os-release
systemctl get-default
systemctl status display-manager.service --no-pager || true
apt-cache policy chromium chromium-browser xinit xserver-xorg
ls -ld /dev/dri /dev/input 2>/dev/null || true
```

`uname -m` 应为 `aarch64` 或兼容 ARM64 的值。如果 Chromium 只能通过 Snap 安装，需要单独验证该系统镜像是否适合 kiosk 场景；工业设备优先使用原生 deb 包。

## 5. 获取 GitHub CI 部署包

生产部署以 GitHub Actions Artifact 为唯一输入。先在 GitHub 上确认 CI 已完成以下步骤：

```text
Web build
Go test
ARM64 package
```

CI Artifact 名称会带版本号，版本号来自根目录 `package.json`：

```text
orangecore-arm64-kiosk-mvp-linux-arm64-v<version>
```

Artifact 内的部署包文件同样带版本号，例如当前 `package.json` 版本为 `0.1.0` 时：

```text
orangecore-arm64-kiosk-mvp-linux-arm64-v0.1.0.tar.gz
```

解压后的包目录为：

```text
orangecore-arm64-kiosk-mvp/
  bin/orangecore-edge
  web/
  config/
  deploy/
  scripts/arm64/
  docs/
```

部署要求只有一个：让 GitHub CI 生成的版本化 tar.gz 出现在 ARM64 设备的 `/tmp`。可以按现场网络条件选择下载方式。

方式一：在设备端直接用 GitHub CLI 下载 Artifact：

```bash
cd /tmp
VERSION=0.1.0
gh run download --repo <owner>/<repo> --name "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}"
```

方式二：在 GitHub Actions 页面下载对应 workflow run 的 Artifact，再传到设备：

```bash
VERSION=0.1.0
scp "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.tar.gz" orangecore@192.168.1.50:/tmp/
```

如果 GitHub Artifact 下载后是一个目录而不是 tar.gz，进入该目录找到 `orangecore-arm64-kiosk-mvp-linux-arm64-v<version>.tar.gz` 后再继续。

本地源码构建只作为开发调试手段，不作为设备端生产部署路径。设备端部署文档以后应优先围绕 GitHub CI Artifact 维护。

## 6. 解压部署包

设备端解压：

```bash
cd /tmp
VERSION=0.1.0
tar -xzf "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.tar.gz"
cd orangecore-arm64-kiosk-mvp
```

## 7. 安装设备依赖

在 ARM64 设备上执行：

```bash
sudo bash scripts/arm64/install-device-deps.sh
```

该脚本会安装：

- `xserver-xorg`
- `xinit`
- `x11-xserver-utils`
- `dbus-x11`
- `fonts-noto-cjk`
- `unclutter`
- `chromium` 或 `chromium-browser`

安装后确认：

```bash
command -v xinit
command -v xset
command -v chromium || command -v chromium-browser
```

如果 Chromium 包不存在，先按当前系统发行版手动安装 Chromium，再继续执行 setup。

## 8. 安装 TextMode Kiosk

在解压后的部署包目录执行：

```bash
sudo bash scripts/arm64/setup-textmode-kiosk.sh
```

默认是生产模式。使用 CI 部署包时，如果缺少 `bin/orangecore-edge` 或 `web/index.html`，脚本会直接失败，不会启用不可运行的 systemd 服务。

仅诊断 Edge 服务时，可显式允许缺少 Web dist：

```bash
sudo bash scripts/arm64/setup-textmode-kiosk.sh --diagnostic-allow-missing-web
```

该模式仍然要求 Edge 二进制存在；浏览器会看到 Edge Service 内置诊断页，不代表 Kiosk Demo 验收通过。

setup 脚本会：

1. 创建 `/opt/orangecore`。
2. 创建 `orangecore` 服务用户。
3. 创建 `kiosk` 登录用户。
4. 将 `kiosk` 加入 `video`、`render`、`input`、`audio` 组。
5. 安装 Edge 二进制到 `/opt/orangecore/bin/orangecore-edge`。
6. 安装 Web 产物到 `/opt/orangecore/web`。
7. 安装配置样例到 `/opt/orangecore/config/device.yaml`。
8. 安装 Kiosk 启动脚本到 `/usr/local/bin/orangecore-kiosk-browser.sh`。
9. 安装 `deploy/systemd` 下的两个 systemd service。
10. 禁用 `display-manager.service`。
11. 设置默认启动目标为 `multi-user.target`。
12. 禁用睡眠/休眠。
13. 记录安装前状态到 `/opt/orangecore/docs/install-state.txt`。

安装后不要直接认为已验收通过，先重启：

```bash
sudo reboot
```

## 9. 重启后设备检查

重启后进入 SSH 或本地 TTY，执行：

```bash
sudo bash scripts/arm64/check-device.sh
```

该脚本把以下项目作为硬检查：

- 默认 target 是 `multi-user.target`
- `orangecore-edge.service` 已安装且 active
- `orangecore-kiosk.service` 已安装且 active
- `xinit`、`xset`、Chromium 可用
- `kiosk` 和 `orangecore` 用户存在
- Chromium 不以 root 用户运行
- `/opt/orangecore/bin/orangecore-edge` 存在且可执行
- `/opt/orangecore/web/index.html` 存在
- `/api/health` 与 `/api/device/status` 可访问
- `/api/health` 返回 `status: ok`

如需手动复查：

```bash
systemctl get-default
systemctl status orangecore-edge.service --no-pager
systemctl status orangecore-kiosk.service --no-pager
curl -fsS http://127.0.0.1:8080/api/health
curl -fsS http://127.0.0.1:8080/api/device/status
```

查看日志：

```bash
journalctl -u orangecore-edge.service -b --no-pager
journalctl -u orangecore-kiosk.service -b --no-pager
```

持续跟踪日志：

```bash
journalctl -u orangecore-edge.service -f
journalctl -u orangecore-kiosk.service -f
```

## 10. 收集验收证据

设备端硬检查通过后，执行：

```bash
sudo bash scripts/arm64/collect-acceptance-evidence.sh
```

该脚本会生成：

```text
/opt/orangecore/docs/acceptance-evidence-*.md
```

证据文件包含：

- 内核与 OS 信息
- CPU 架构
- systemd 默认 target
- Display Manager 状态
- Edge/Kiosk service 状态
- 已安装 unit 文件
- `/opt/orangecore` 产物清单
- 用户和用户组
- `/dev/dri`、`/dev/input`、运行时目录
- Chromium/Xorg 依赖
- Edge API 返回值
- 最近 service 日志
- 手工目视检查表

脚本不会代替目视确认。仍需人工填写：

| 检查项 | 期望 |
|---|---|
| 是否进入完整桌面 | 否 |
| 是否显示 OrangeCore ARM64 Kiosk MVP 页面 | 是 |
| 页面是否显示本地 Edge API 可达 | 是 |
| 触摸或鼠标是否符合当前设备预期 | 是或记录异常 |
| 断电重启后是否自动恢复 | 是 |

把生成的 `acceptance-evidence-*.md` 回传到开发机时，可使用：

```bash
DEVICE=orangecore@192.168.1.50
scp "$DEVICE:/opt/orangecore/docs/acceptance-evidence-*.md" .
```

## 11. 升级和重复部署

代码变更后，先等待 GitHub Actions 重新生成新的 `orangecore-arm64-kiosk-mvp-linux-arm64-v<version>.tar.gz`，再下载到设备的 `/tmp` 并解压。进入新的解压目录后执行：

```bash
cd /tmp/orangecore-arm64-kiosk-mvp
sudo bash scripts/arm64/setup-textmode-kiosk.sh
sudo systemctl restart orangecore-edge.service
sudo systemctl restart orangecore-kiosk.service
```

如果升级涉及 Chromium、Xorg、用户组或默认 target，建议直接重启：

```bash
sudo reboot
```

重复部署会覆盖：

- `/opt/orangecore/bin/orangecore-edge`
- `/opt/orangecore/web`
- `/opt/orangecore/config/device.yaml`
- `/usr/local/bin/orangecore-kiosk-browser.sh`
- `/etc/systemd/system/orangecore-edge.service`
- `/etc/systemd/system/orangecore-kiosk.service`

如果设备上的 `/opt/orangecore/config/device.yaml` 已经手工调整，重复部署前先备份：

```bash
sudo cp /opt/orangecore/config/device.yaml /opt/orangecore/config/device.yaml.bak.$(date +%Y%m%d-%H%M%S)
```

## 12. 回滚到桌面或普通启动

回滚不会删除 `/opt/orangecore`，只停止并禁用 OrangeCore 服务，恢复图形 target 和 Display Manager。

执行：

```bash
sudo systemctl disable --now orangecore-kiosk.service
sudo systemctl disable --now orangecore-edge.service
sudo systemctl unmask sleep.target suspend.target hibernate.target hybrid-sleep.target 2>/dev/null || true
sudo systemctl set-default graphical.target
sudo systemctl enable --now display-manager.service
sudo reboot
```

如果 `display-manager.service` 无法启用，查具体服务：

```bash
systemctl list-unit-files | grep -E 'gdm|lightdm|sddm|lxdm'
```

然后按实际服务启用，例如：

```bash
sudo systemctl enable --now lightdm
```

如果需要完整清理 OrangeCore 文件，先确认服务已停止，再手工删除 `/opt/orangecore` 和 `/usr/local/bin/orangecore-kiosk-browser.sh`。不要把删除动作作为默认回滚步骤。

## 13. 常见问题

### 13.1 屏幕黑屏

检查：

```bash
journalctl -u orangecore-kiosk.service -b --no-pager
which xinit
which chromium || which chromium-browser
id kiosk
ls -ld /dev/dri /dev/input 2>/dev/null || true
cat /etc/X11/Xwrapper.config 2>/dev/null || true
```

常见原因：

- Chromium 未安装。
- Xorg 无法访问显卡或输入设备。
- `kiosk` 用户未加入 `video`、`render`、`input` 组。
- `/run/orangecore-kiosk` 权限异常。
- 发行版要求调整 Xorg rootless 权限，例如 `allowed_users=anybody`。
- 显示驱动或屏幕参数异常。

### 13.2 浏览器打开但页面不是 Demo

检查 Edge 服务和 Web 产物：

```bash
curl -fsS http://127.0.0.1:8080/api/health
ls -la /opt/orangecore/web
systemctl cat orangecore-edge.service
```

如果 `/opt/orangecore/web/index.html` 不存在，重新部署完整包：

```bash
cd /tmp/orangecore-arm64-kiosk-mvp
sudo bash scripts/arm64/setup-textmode-kiosk.sh
sudo systemctl restart orangecore-edge.service orangecore-kiosk.service
```

### 13.3 Kiosk 反复重启

`orangecore-kiosk-browser.sh` 会在启动 Chromium 前等待 Edge 健康检查：

```bash
curl -fsS http://127.0.0.1:8080/api/health
```

如果 60 秒内未就绪，Kiosk service 会退出并由 systemd 重启。优先检查：

```bash
journalctl -u orangecore-edge.service -b --no-pager
journalctl -u orangecore-kiosk.service -b --no-pager
systemctl cat orangecore-edge.service
ls -la /opt/orangecore/bin /opt/orangecore/web
```

### 13.4 `check-device.sh` 有 WARN

WARN 不一定代表部署失败，但需要记录风险。例如：

- `display-manager.service` 仍 active：可能会抢占图形会话。
- `/dev/dri` 不存在：可能没有 GPU 节点或驱动未加载。
- `/dev/input` 不存在：可能触摸/鼠标不可用。
- `kiosk` 缺少 `render` 或 `input` 组：可能影响显示或输入。

如果 hard failure 为 0，但存在 WARN，可以继续做目视验收，并把 WARN 写入验收记录。

## 14. 手动安装参考

优先使用 `scripts/arm64/setup-textmode-kiosk.sh`。仅在调试脚本本身时才参考本节。

CI Artifact 解压目录可按以下方式手动安装：

```bash
sudo mkdir -p /opt/orangecore/bin /opt/orangecore/web /opt/orangecore/config /opt/orangecore/docs
sudo cp bin/orangecore-edge /opt/orangecore/bin/orangecore-edge
sudo cp -R web/. /opt/orangecore/web/
sudo cp config/device.example.yaml /opt/orangecore/config/device.yaml
sudo cp deploy/scripts/orangecore-kiosk-browser.sh /usr/local/bin/orangecore-kiosk-browser.sh
sudo cp deploy/systemd/orangecore-edge.service /etc/systemd/system/
sudo cp deploy/systemd/orangecore-kiosk.service /etc/systemd/system/
sudo chmod +x /opt/orangecore/bin/orangecore-edge /usr/local/bin/orangecore-kiosk-browser.sh
sudo systemctl daemon-reload
sudo systemctl set-default multi-user.target
sudo systemctl enable orangecore-edge.service orangecore-kiosk.service
```

## 15. 验收记录模板

| 项目 | 结果 | 备注 |
|---|---|---|
| ARM64 型号 |  | 例如 RK3588/RK3568 |
| OS 版本 |  |  |
| Chromium 包名 |  | chromium/chromium-browser |
| 默认 target |  | multi-user.target |
| Edge service |  | active/failed |
| Kiosk service |  | active/failed |
| 是否进入桌面 |  | 是/否 |
| 是否显示 Demo |  | 是/否 |
| 触摸/鼠标 |  | 正常/异常 |
| 中文字体 |  | 正常/异常 |
| 断电重启恢复 |  | 正常/异常 |
| 验收证据文件 |  | `/opt/orangecore/docs/acceptance-evidence-*.md` |
