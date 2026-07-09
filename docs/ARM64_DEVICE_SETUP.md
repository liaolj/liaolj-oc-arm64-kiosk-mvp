# ARM64 设备端配置手册

本手册用于在 ARM64 嵌入式 Linux 设备上验证 OrangeCore TextMode Kiosk MVP。

## 1. 适用环境

推荐环境：

- Debian / Ubuntu / Rockchip Debian / Armbian 类系统
- systemd
- ARM64 / aarch64
- HDMI 或 MIPI/DSI 屏幕
- 已有 GUI 系统也可以，但本项目会禁用 Display Manager

## 2. 设备端目标状态

```text
systemctl get-default
# multi-user.target
```

目标服务：

```text
orangecore-edge.service   active
orangecore-kiosk.service  active
```

屏幕目标：

```text
不进入桌面
直接显示 OrangeCore ARM64 Kiosk MVP 页面
```

## 3. 构建产物

在开发机或 CI 上执行：

```bash
npm ci
npm run build:web
npm run build:edge:arm64
npm run package:arm64
```

产物：

```text
apps/web/dist/
dist/orangecore-edge-linux-arm64
```

如果从 GitHub Actions 下载 Artifact，产物是：

```text
orangecore-arm64-kiosk-mvp-linux-arm64.tar.gz
```

本地 `npm run package:arm64` 与 GitHub Actions 使用同一个打包脚本，都会生成上述 tar.gz。

解压后的 CI 包目录为：

```text
orangecore-arm64-kiosk-mvp/
  bin/orangecore-edge
  web/
  config/
  deploy/
  scripts/arm64/
  docs/
```

## 4. 安装设备依赖

把源码目录或 CI 包解压目录复制到 ARM64 设备后执行：

```bash
sudo bash scripts/arm64/install-device-deps.sh
```

该脚本会安装：

- xserver-xorg
- xinit
- x11-xserver-utils
- dbus-x11
- fonts-noto-cjk
- unclutter
- chromium 或 chromium-browser

## 5. 配置 TextMode Kiosk

如果使用 GitHub Actions Artifact，先解压并进入目录：

```bash
tar -xzf orangecore-arm64-kiosk-mvp-linux-arm64.tar.gz
cd orangecore-arm64-kiosk-mvp
```

如果使用源码目录，需要先完成构建：

```bash
npm ci
npm run build:web
npm run build:edge:arm64
```

然后执行安装：

```bash
sudo bash scripts/arm64/setup-textmode-kiosk.sh
```

默认是生产模式：如果缺少 `bin/orangecore-edge` / `dist/orangecore-edge-linux-arm64`，或缺少 `web/index.html` / `apps/web/dist/index.html`，脚本会硬失败，不会启用不可运行的 systemd 服务。

仅诊断 Edge 服务时，可显式允许缺少 Web dist：

```bash
sudo bash scripts/arm64/setup-textmode-kiosk.sh --diagnostic-allow-missing-web
```

该模式仍然要求 Edge 二进制存在；浏览器会看到 Edge Service 内置诊断页，不代表 Kiosk Demo 验收通过。

该脚本会：

1. 创建 `/opt/orangecore`。
2. 创建 `orangecore` 服务用户。
3. 创建 `kiosk` 登录用户。
4. 安装 Edge 二进制到 `/opt/orangecore/bin/orangecore-edge`。
5. 安装 Web 产物到 `/opt/orangecore/web`。
6. 安装 Kiosk 脚本到 `/usr/local/bin/orangecore-kiosk-browser.sh`。
7. 安装 systemd service。
8. 禁用 Display Manager。
9. 设置默认启动目标为 `multi-user.target`。
10. 禁用睡眠/休眠。
11. 记录安装前的 `systemctl get-default` 与 `display-manager.service` 状态到 `/opt/orangecore/docs/install-state.txt`。

然后重启：

```bash
sudo reboot
```

## 6. 设备检查

重启后进入 SSH 或本地 TTY，执行：

```bash
sudo bash scripts/arm64/check-device.sh
```

如需保存可回传的验收记录，再执行：

```bash
sudo bash scripts/arm64/collect-acceptance-evidence.sh
```

该脚本会在 `/opt/orangecore/docs/acceptance-evidence-*.md` 中记录系统、service、API、日志、依赖和手工目视检查表。它不会代替目视确认，仍需人工填写“是否不进入桌面”“是否显示 Demo”“回滚命令是否适配当前 Display Manager”等结果。

手动检查：

```bash
systemctl get-default
systemctl status orangecore-edge.service
systemctl status orangecore-kiosk.service
curl http://127.0.0.1:8080/api/health
curl http://127.0.0.1:8080/api/device/status
```

查看日志：

```bash
journalctl -u orangecore-edge.service -f
journalctl -u orangecore-kiosk.service -f
```

## 7. 常见问题

### 7.1 屏幕黑屏

检查：

```bash
journalctl -u orangecore-kiosk.service -b
which xinit
which chromium || which chromium-browser
id kiosk
```

常见原因：

- Chromium 未安装。
- Xorg 无法访问显卡或输入设备。
- `kiosk` 用户未加入 `video`、`render`、`input` 组。
- 显示驱动或屏幕参数异常。

### 7.2 浏览器打开但页面不是 Demo

检查 Edge 服务：

```bash
curl http://127.0.0.1:8080/api/health
ls -la /opt/orangecore/web
```

如果 `/opt/orangecore/web/index.html` 不存在，重新构建并安装：

```bash
npm run build:web
sudo bash scripts/arm64/setup-textmode-kiosk.sh
```

### 7.3 Kiosk 反复重启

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

### 7.4 禁用桌面后需要回滚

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

## 8. 手动安装路径

如果不使用脚本，可以手动安装：

CI Artifact 解压目录使用：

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

源码构建目录使用：

```bash
sudo mkdir -p /opt/orangecore/bin /opt/orangecore/web /opt/orangecore/config /opt/orangecore/docs
sudo cp dist/orangecore-edge-linux-arm64 /opt/orangecore/bin/orangecore-edge
sudo cp -R apps/web/dist/. /opt/orangecore/web/
sudo cp config/device.example.yaml /opt/orangecore/config/device.yaml
sudo cp deploy/scripts/orangecore-kiosk-browser.sh /usr/local/bin/orangecore-kiosk-browser.sh
sudo cp deploy/systemd/orangecore-edge.service /etc/systemd/system/
sudo cp deploy/systemd/orangecore-kiosk.service /etc/systemd/system/
sudo chmod +x /opt/orangecore/bin/orangecore-edge /usr/local/bin/orangecore-kiosk-browser.sh
sudo systemctl daemon-reload
sudo systemctl set-default multi-user.target
sudo systemctl enable orangecore-edge.service orangecore-kiosk.service
```

## 9. 验收记录模板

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
