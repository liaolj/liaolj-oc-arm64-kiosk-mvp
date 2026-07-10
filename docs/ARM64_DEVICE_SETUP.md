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

设备端不需要 Node.js、npm 或 Go。生产部署只使用 GitHub Actions 发布到 GitHub Release 的 ARM64 `.deb` 安装包，设备端不执行前端构建或 Go 编译。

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
  A["推送与 package.json 一致的 Tag"] --> B["GitHub Actions 创建 Release"]
  B --> C["下载 ARM64 deb 安装包"]
  C --> D["apt 安装应用与系统依赖"]
  D --> E["重启设备"]
  E --> F["systemd 自动启动 Edge 与 Kiosk"]
  F --> G["执行 orangecore-kiosk-check"]
  G --> H["执行 orangecore-kiosk-collect-evidence"]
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

## 5. 获取 GitHub Release 安装包

生产部署以 GitHub Release 的 `.deb` 为唯一输入。发布前确认 CI 已完成以下 job：

```text
Web build
Go test
Package linux arm64
Publish GitHub Release
```

Release Tag 必须与根目录 `package.json` 版本一致，可带 `v` 前缀。例如版本 `0.2.0` 对应 `0.2.0` 或 `v0.2.0`。Release Assets 包含：

```text
orangecore-arm64-kiosk-mvp_<version>_arm64.deb
orangecore-arm64-kiosk-mvp-linux-arm64-v<version>.tar.gz
orangecore-arm64-kiosk-mvp-linux-arm64-v<version>.sha256
```

其中 `.deb` 是 Ubuntu 24.04 ARM64 的直接安装包；`.tar.gz` 只保留为调试和手动恢复路径。

方式一：设备端使用 GitHub CLI 从 Release 下载：

```bash
cd /tmp
VERSION=0.2.0
gh release download "$VERSION" \
  --repo liaolj/liaolj-oc-arm64-kiosk-mvp \
  --pattern "orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb" \
  --pattern "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.sha256"
```

如果 Tag 使用 `v0.2.0`，上面 `gh release download` 的第一个参数相应改为 `v${VERSION}`，文件名仍不带额外 `v`。

方式二：在 GitHub Release 页面下载后传到设备：

```bash
VERSION=0.2.0
scp "orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb" orangecore@192.168.1.50:/tmp/
scp "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.sha256" orangecore@192.168.1.50:/tmp/
```

本地源码构建和 Actions Artifact 只作为开发调试手段，不作为设备端生产部署入口。

## 6. 校验并直接安装

安装前校验下载的 `.deb`：

```bash
cd /tmp
VERSION=0.2.0
grep "orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb" \
  "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.sha256" | sha256sum -c -
```

使用 `apt` 直接安装：

```bash
sudo apt update
sudo apt install "./orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb"
```

不要只运行 `sudo dpkg -i`，因为 `dpkg` 不会主动解析依赖。`apt install ./...deb` 会安装应用以及以下系统依赖：

- `xserver-xorg`
- `xinit`
- `x11-xserver-utils`
- `dbus-x11`
- `fonts-noto-cjk`
- `unclutter`
- `chromium` 或 `chromium-browser`

安装包还会自动完成：

1. 安装 Edge 二进制与 Web 文件到 `/opt/orangecore`。
2. 安装并启用两个 systemd service。
3. 创建 `orangecore` 和 `kiosk` 非 root 用户。
4. 禁用 Display Manager，切换默认 target 到 `multi-user.target`。
5. 安装 `orangecore-kiosk-check` 和 `orangecore-kiosk-collect-evidence` 命令。

安装后确认浏览器和应用文件：

```bash
command -v xinit
command -v xset
command -v chromium || command -v chromium-browser
test -x /opt/orangecore/bin/orangecore-edge
test -f /opt/orangecore/web/index.html
```

Ubuntu 24.04 的 Chromium 可能由 `chromium-browser` 过渡包安装为 Snap。安装后如果仍找不到 Chromium，先为当前系统镜像补齐浏览器，再重启。CI 安装包不会捆绑浏览器本体。

## 7. 重启进入 TextMode Kiosk

安装完成后重启：

```bash
sudo reboot
```

安装包只启用服务，不在安装过程中抢占当前图形会话；重启后才正式进入 text mode kiosk。

## 8. 重启后设备检查

重启后进入 SSH 或本地 TTY，执行：

```bash
sudo orangecore-kiosk-check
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

## 9. 收集验收证据

设备端硬检查通过后，执行：

```bash
sudo orangecore-kiosk-collect-evidence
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

## 10. 升级和重复部署

代码变更后，先更新 `package.json` 版本并推送同版本 Tag。等待 GitHub Release 生成新的 `.deb` 后，下载到设备并执行：

```bash
cd /tmp
VERSION=<new-version>
sudo apt install "./orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb"
sudo reboot
```

升级安装会覆盖二进制、Web 资源、文档、启动脚本和 systemd units，但不会覆盖设备已有的：

- `/opt/orangecore/config/device.yaml`
- `/home/kiosk` 下的 Chromium profile
- 已生成的验收证据

升级后使用以下命令确认版本和状态：

```bash
cat /opt/orangecore/VERSION
sudo orangecore-kiosk-check
```

## 11. 卸载和回滚到原启动模式

安装包首次安装时会记录原默认 target 和 Display Manager 状态。卸载时，维护脚本会停止 OrangeCore 服务、解除睡眠 target 屏蔽，并尽量恢复安装前状态：

```bash
sudo apt remove orangecore-arm64-kiosk-mvp
sudo reboot
```

如需同时清理包状态和生成的设备配置：

```bash
sudo apt purge orangecore-arm64-kiosk-mvp
```

如自动恢复不符合当前设备状态，可手动执行：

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

不要在包仍处于已安装状态时手工删除 `/opt/orangecore`、systemd unit 或 `/usr/local/bin/orangecore-kiosk-browser.sh`。

## 12. 常见问题

### 12.1 屏幕黑屏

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

### 12.2 浏览器打开但页面不是 Demo

检查 Edge 服务和 Web 产物：

```bash
curl -fsS http://127.0.0.1:8080/api/health
ls -la /opt/orangecore/web
systemctl cat orangecore-edge.service
```

如果 `/opt/orangecore/web/index.html` 不存在，重新安装当前 `.deb`：

```bash
cd /tmp
VERSION=0.2.0
sudo apt install --reinstall "./orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb"
sudo reboot
```

### 12.3 Kiosk 反复重启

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

### 12.4 `orangecore-kiosk-check` 有 WARN

WARN 不一定代表部署失败，但需要记录风险。例如：

- `display-manager.service` 仍 active：可能会抢占图形会话。
- `/dev/dri` 不存在：可能没有 GPU 节点或驱动未加载。
- `/dev/input` 不存在：可能触摸/鼠标不可用。
- `kiosk` 缺少 `render` 或 `input` 组：可能影响显示或输入。

如果 hard failure 为 0，但存在 WARN，可以继续做目视验收，并把 WARN 写入验收记录。

## 13. tar.gz 手动恢复参考

生产部署优先使用 GitHub Release 中的 `.deb`。只有 `.deb` 无法使用或需要调试安装脚本时才参考本节。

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

## 14. 验收记录模板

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
