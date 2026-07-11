# ARM64 设备端部署手册

本手册用于把 OrangeCore ARM64 TextMode Kiosk MVP 部署到真实 ARM64 嵌入式 Linux 设备，并完成 Kiosk 与 BL237 N2161 数字输出的验收闭环。

`0.3.1` 只增加 N2161 的 16 路 DO 单独控制与有限流水灯。不要在本阶段引入 DI/AI/AO、数据库、MQTT、Docker、OTA 或完整 MES 业务。

## 1. 适用环境

推荐环境：

- Debian / Ubuntu / Rockchip Debian / Armbian 类系统
- systemd
- ARM64 / aarch64
- HDMI 或 MIPI/DSI 屏幕
- 推荐 19 寸、1920x1080 可触控面板；界面按大尺寸 Pad 的触控距离和操作方式设计
- 已有 GUI 系统也可以，但本项目会禁用 Display Manager，而不是删除桌面环境

设备端不需要 Node.js、npm 或 Go。生产部署只使用 GitHub Actions 发布到 GitHub Release 的 ARM64 `.deb` 安装包，设备端不执行前端构建或 Go 编译。

CI 在 Ubuntu 24.04 runner/container 中构建和检查 `.deb`。当前 BL237 现场设备已确认为 Ubuntu 20.04.6；安装前必须让 `apt` 完成 Depends 解析并执行本文预检。这里不承诺兼容未经验证的 ARM64 发行版或系统镜像。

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
| IO transport | 厂商 `iolibn` 创建的 SysV shared memory |
| IO 配置 | `/opt/orangecore/config/io.env`，安装后默认不存在且写入 disabled |
| IO 范围 | N2161 `DO1=1000` 至 `DO16=1015` |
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
  G --> H["IO disabled 下只读验证 SHM"]
  H --> I["安全负载上逐路与流水灯验收"]
  I --> J["收集证据并填写物理验收结果"]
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

### 4.1 当前开发设备的 SSH 入口

本开发机已在用户级 SSH 配置 `~/.ssh/config` 中定义设备别名 `bl237`。当前解析结果为：

| 项目 | 值 |
|---|---|
| SSH 别名 | `bl237` |
| 地址 | `192.168.1.169:22` |
| 登录用户 | `root` |
| 设备主机名 | `BL370-bliiot` |

日常诊断和部署优先使用别名，不要在脚本或仓库中硬编码私钥路径、密码或 Token：

```bash
ssh bl237
scp ./orangecore-arm64-kiosk-mvp_<version>_arm64.deb bl237:/tmp/
```

认证由本开发机已有的 SSH 私钥或 `ssh-agent` 完成。项目不保存、不读取也不提交任何登录密码或私钥；更换开发机时，只需在该开发机的 `~/.ssh/config` 中重新建立同名别名即可。

### 4.2 BL237 驱动零写入预检

部署包不包含厂商驱动。安装前确认系统镜像已有 `iolibn`，并记录原始文件指纹和共享内存状态：

```bash
systemctl is-enabled iolibn.service
systemctl is-active iolibn.service
sha256sum /usr/sbin/iolibn
ipcs -m
/usr/sbin/ion show
```

`ion show` 只用于人工只读核对，Edge 不会执行该命令。当前 N2161 应显示 slot 1、16 路 `DO_PNP`、地址 `1000-1015`。如果模块、地址或 segment size 不是预期值，保持 IO disabled，不能靠修改 ftok 配置绕过 ABI 检查。

部署前还必须确认生产执行器已断开，或者暂不启用 IO。`0/OFF` 的电气含义需要由接线图、万用表或现场工程师确认。

## 5. 获取 GitHub Release 安装包

生产部署以 GitHub Release 的 `.deb` 为唯一输入。发布前确认 CI 已完成以下 job：

```text
Web build
Go test
Package linux arm64
Publish GitHub Release
```

Release Tag 必须与根目录 `package.json` 版本一致，可带 `v` 前缀。例如版本 `0.3.1` 对应 `0.3.1` 或 `v0.3.1`。Release Assets 包含：

```text
orangecore-arm64-kiosk-mvp_<version>_arm64.deb
orangecore-arm64-kiosk-mvp-linux-arm64-v<version>.tar.gz
orangecore-arm64-kiosk-mvp-linux-arm64-v<version>.sha256
```

其中 `.deb` 是 ARM64 Linux 的直接安装包，并在 Ubuntu 24.04 CI 环境组装和检查；`.tar.gz` 只保留为调试和手动恢复路径。

方式一：设备端使用 GitHub CLI 从 Release 下载：

```bash
cd /tmp
VERSION=0.3.1
gh release download "$VERSION" \
  --repo liaolj/liaolj-oc-arm64-kiosk-mvp \
  --pattern "orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb" \
  --pattern "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.sha256"
```

如果 Tag 使用 `v0.3.1`，上面 `gh release download` 的第一个参数相应改为 `v${VERSION}`，文件名仍不带额外 `v`。

方式二：在 GitHub Release 页面下载后传到设备：

```bash
VERSION=0.3.1
scp "orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb" orangecore@192.168.1.50:/tmp/
scp "orangecore-arm64-kiosk-mvp-linux-arm64-v${VERSION}.sha256" orangecore@192.168.1.50:/tmp/
```

本地源码构建和 Actions Artifact 只作为开发调试手段，不作为设备端生产部署入口。

## 6. 校验并直接安装

安装前校验下载的 `.deb`：

```bash
cd /tmp
VERSION=0.3.1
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
6. 安装 `io.env.example`，但不创建 `io.env`、不启用 IO 写入。

安装包不会安装、覆盖、启停或重启 `/usr/sbin/ion`、`/usr/sbin/iolibn` 与 `iolibn.service`。

安装后确认浏览器和应用文件：

```bash
command -v xinit
command -v xset
command -v chromium || command -v chromium-browser
test -x /opt/orangecore/bin/orangecore-edge
test -f /opt/orangecore/web/index.html
test -f /opt/orangecore/config/io.env.example
test ! -e /opt/orangecore/config/io.env
```

Ubuntu 的 Chromium 可能由 `chromium-browser` 过渡包安装为 Snap。安装后如果仍找不到 Chromium，先为当前系统镜像补齐浏览器，再重启。CI 安装包不会捆绑浏览器本体。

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
- `/api/io/status` 可访问，并在默认 disabled 下返回 `sysv-shm/ready`
- `/api/health` 返回 `status: ok`

如需手动复查：

```bash
systemctl get-default
systemctl status orangecore-edge.service --no-pager
systemctl status orangecore-kiosk.service --no-pager
curl -fsS http://127.0.0.1:8080/api/health
curl -fsS http://127.0.0.1:8080/api/device/status
curl -fsS http://127.0.0.1:8080/api/io/status
systemctl show orangecore-edge.service -p After -p Requires
systemctl cat orangecore-edge.service | grep PrivateIPC || true
```

IO 默认检查结果必须包含：

```json
{"enabled":false,"feedback":"command_only","transport":{"kind":"sysv-shm","state":"ready"},"module":{"name":"N2161","state":"work"}}
```

实际响应还会包含输出和流水灯状态。完整快照中的 `commandValue` 为布尔值；transport 失败时为 `null`，GUI 必须显示 `UNKNOWN`，不能显示为 OFF。GUI 通过顺序轮询保持卡片命令态和流水灯进度同步，单路写入必须等待 Edge 回读后再更新；浏览器刷新后从服务端状态恢复。`Requires=` 不应包含 `iolibn.service`，unit 不得启用 `PrivateIPC=true`，且设备检查会比较 Edge 与 `iolibn` 的实际 IPC namespace；否则 Edge 无法访问厂商 SysV segment。当前现场 systemd 245 不识别 `PrivateIPC=`，所以 unit 使用默认 host namespace；不能用 `systemctl show -p PrivateIPC` 作为验收依据。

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

### 8.1 启用受控 IO 测试

只有在预检通过、生产执行器已隔离且确认 `0` 为安全 OFF 后执行：

```bash
sudo cp /opt/orangecore/config/io.env.example /opt/orangecore/config/io.env
sudoedit /opt/orangecore/config/io.env
sudo chown root:orangecore /opt/orangecore/config/io.env
sudo chmod 0640 /opt/orangecore/config/io.env
sudo systemctl restart orangecore-edge.service
curl -fsS http://127.0.0.1:8080/api/io/status
```

把 `ORANGECORE_IO_ENABLED` 改为 `true`，并把 `ORANGECORE_IO_OUTPUTS` 缩小到已经接入安全测试负载的通道。测试期间不得再运行 `ion set` 或其他共享内存 writer。依次完成：逐路 ON/OFF、3 轮 500 ms 流水灯、中途停止、页面刷新、Edge 重启，最后确认全部物理输出 OFF。

页面和 API 的 `command_only` 不是独立电气反馈。详细 API、ABI、安全边界与 segment 恢复流程见 `docs/IO_CONTROL.md`。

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
- `iolibn` 状态、SysV segment、IO 配置和 `/api/io/status`
- 最近 service 日志
- 屏幕与物理 DO 手工检查表

脚本不会代替目视确认。仍需人工填写：

| 检查项 | 期望 |
|---|---|
| 是否进入完整桌面 | 否 |
| 是否显示 OrangeCore ARM64 Kiosk MVP 页面 | 是 |
| 页面是否显示本地 Edge API 可达 | 是 |
| 19 寸触控面板上卡片和图标是否易于点按且无需 hover | 是或记录异常 |
| DO 卡片与 Edge 回读命令态是否同步 | 是或记录异常 |
| IO disabled 预检期间是否零输出变化 | 是 |
| 逐路命令与物理通道是否一一对应 | 是或记录异常 |
| 流水灯是否最多一路 ON 且最终全 OFF | 是 |
| 断电重启后是否自动恢复 | 是 |

把生成的 `acceptance-evidence-*.md` 回传到开发机时，可使用：

```bash
DEVICE=orangecore@192.168.1.50
scp "$DEVICE:/opt/orangecore/docs/acceptance-evidence-*.md" .
```

## 10. 升级和重复部署

代码变更后，先更新 `package.json` 版本并推送同版本 Tag。等待 GitHub Release 生成新的 `.deb` 后，下载到设备并执行：

升级会保留现场 `io.env`。进入维护窗口后，先隔离生产负载、请求全 OFF，并临时把 IO 改为 disabled；新版本完成零写入预检后再重新启用：

```bash
curl -fsS -X POST http://127.0.0.1:8080/api/io/all-off || true
sudo sed -i 's/^ORANGECORE_IO_ENABLED=.*/ORANGECORE_IO_ENABLED=false/' /opt/orangecore/config/io.env 2>/dev/null || true
sudo systemctl restart orangecore-edge.service
```

```bash
cd /tmp
VERSION=<new-version>
sudo apt install "./orangecore-arm64-kiosk-mvp_${VERSION}_arm64.deb"
sudo reboot
```

升级安装会覆盖二进制、Web 资源、文档、启动脚本和 systemd units，但不会覆盖设备已有的：

- `/opt/orangecore/config/device.yaml`
- `/opt/orangecore/config/io.env`（如现场已显式创建）
- `/home/kiosk` 下的 Chromium profile
- 已生成的验收证据

升级后使用以下命令确认版本和状态：

```bash
cat /opt/orangecore/VERSION
sudo orangecore-kiosk-check
```

## 11. 卸载和回滚到原启动模式

卸载前先在物理安全条件下请求全 OFF，再把 IO 设为 disabled：

```bash
curl -fsS -X POST http://127.0.0.1:8080/api/io/all-off || true
sudo sed -i 's/^ORANGECORE_IO_ENABLED=.*/ORANGECORE_IO_ENABLED=false/' /opt/orangecore/config/io.env 2>/dev/null || true
sudo systemctl restart orangecore-edge.service
```

软件全 OFF 失败时，先通过硬件急停、断开执行器电源或现场隔离确保安全。不要在负载仍连接时直接重启 `iolibn` 或执行 `ipcrm`。

安装包首次安装时会记录原默认 target 和 Display Manager 状态。卸载时，维护脚本会停止 OrangeCore 服务、解除睡眠 target 屏蔽，并尽量恢复安装前状态：

```bash
sudo apt remove orangecore-arm64-kiosk-mvp
sudo reboot
```

普通 remove 会把现场 `io.env` 重命名为 `io.env.disabled-on-remove`，避免以后重新安装时意外恢复写权限；不会重启或删除厂商 `iolibn`。如需恢复配置，必须重新执行安全验收后再显式改回有效文件名。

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
- `getty@tty1.service` 与 Kiosk 同时占用 `tty1`，Xorg 日志出现 `VT_ACTIVATE failed`、`Switching VT failed`，或 Kiosk 被 `SIGHUP` 终止。
- Xorg 无法访问显卡或输入设备。
- `kiosk` 用户未加入 `video`、`render`、`input` 组。
- `/run/orangecore-kiosk` 权限异常。
- 发行版要求调整 Xorg rootless 权限，例如 `allowed_users=anybody`。
- 显示驱动或屏幕参数异常。

当前 unit 通过 `Conflicts=getty@tty1.service` 独占 `tty1`。如果设备仍出现界面短暂显示后消失，检查：

```bash
systemctl is-active getty@tty1.service
grep -E 'VT_ACTIVATE|Switching VT' /home/kiosk/.local/share/xorg/Xorg.0.log
```

在没有窗口管理器的最小 Xorg 会话中，Chromium 的 `--kiosk` 不一定会自动把窗口扩展到全屏。启动脚本会读取 `xrandr` 的当前分辨率，并显式设置 `--window-position=0,0` 与 `--window-size=<当前分辨率>`。否则可能只显示左半边界面，右半边保持黑色。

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
VERSION=0.3.1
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

### 12.5 IO 显示 unavailable 或 abi_mismatch

只做只读检查，不调用任何写接口：

```bash
systemctl status iolibn.service --no-pager
systemctl show orangecore-edge.service -p After -p Requires
systemctl cat orangecore-edge.service | grep PrivateIPC || true
ipcs -m
curl -fsS http://127.0.0.1:8080/api/io/status
journalctl -u orangecore-edge.service -b --no-pager
```

- `unavailable`：ftok 路径、segment、权限或 peer 当前不可读。Edge/Kiosk 应继续运行。
- `abi_mismatch`：segment size、N2161 模块、DO_PNP 类型、通道数、地址或数据边界不符合已批准契约。
- `ready`：只表示 SHM、另一个 attachment 与 topology 检查通过；`Nattch` 不能证明另一个 attachment 的进程身份，也不证明物理输出在线。

保持 `ORANGECORE_IO_ENABLED=false`。不要以 root 运行 Edge、不要给 Edge 增加 IPC capability、不要修改共享内存权限，也不要通过修改期望模块或 ftok 参数绕过检查。segment 的受控清理与恢复步骤见 `docs/IO_CONTROL.md`；执行前必须物理隔离输出负载。

## 13. tar.gz 手动恢复参考

生产部署优先使用 GitHub Release 中的 `.deb`。只有 `.deb` 无法使用或需要调试安装脚本时才参考本节。

CI Artifact 解压目录可按以下方式手动安装：

```bash
sudo mkdir -p /opt/orangecore/bin /opt/orangecore/web /opt/orangecore/config /opt/orangecore/docs
sudo cp bin/orangecore-edge /opt/orangecore/bin/orangecore-edge
sudo cp -R web/. /opt/orangecore/web/
sudo cp config/device.example.yaml /opt/orangecore/config/device.yaml
sudo cp config/io.env.example /opt/orangecore/config/io.env.example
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
| iolibn service |  | active/failed |
| IO disabled 预检 |  | `sysv-shm/ready`，零物理变化 |
| N2161 地址 |  | `1000-1015` 或实际启用子集 |
| 单路物理映射 |  | 正常/异常 |
| 流水灯 |  | 3 轮 500 ms，最终全 OFF |
| 是否进入桌面 |  | 是/否 |
| 是否显示 Demo |  | 是/否 |
| 触摸/鼠标 |  | 正常/异常 |
| 中文字体 |  | 正常/异常 |
| 断电重启恢复 |  | 正常/异常 |
| 验收证据文件 |  | `/opt/orangecore/docs/acceptance-evidence-*.md` |
