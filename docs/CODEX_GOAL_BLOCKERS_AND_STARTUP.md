# Codex Goal 阻塞点清单与一次性启动指南

本文档用于在 Codex APP 中启动 `Phase 0.3：ARM64 TextMode Kiosk + N2161 DO Test` 前，先清掉高概率阻塞点，并提供一个可直接复制使用的 Goal Meta Prompt。

## 1. 结论

本项目适合用 Codex APP Goal 一次性推进“本地工程完善 + CI 打包 + 设备端脚本完善”。

但真实 ARM64 设备的开机、显示、触摸、Chromium Kiosk 和 systemd 状态验证，只有在 Codex 可以访问真实设备，或人工在设备上执行脚本后反馈结果时，才能闭环完成。

因此建议采用：

```text
启动前人工清障
  → 启动一个 Master Goal
  → Codex 完成本地工程与 CI
  → 如有 ARM64 SSH 权限，继续执行设备端验证
  → 如无设备权限，输出设备端手动验证清单
```

## 2. Goal 启动前必须清掉的阻塞点

### B1：当前目录不是 Git 仓库

影响：Codex 类 Agent 通常依赖 Git diff、commit、clean worktree 来管理变更；非 Git 仓库会影响任务收敛和最终审查。

处理：

```bash
git init
git add .
git commit -m "chore: initialize arm64 textmode kiosk mvp"
```

### B2：开发机缺少 Go

影响：`npm run test:edge`、`npm run build:edge:arm64` 会失败。

处理：安装 Go 1.22+，然后验证：

```bash
go version
npm run test:edge
npm run build:edge:arm64
```

本机当前补充记录：交互式 shell 中 `which go` 为 `/Users/tuanwa/.local/go/bin/go`，正确版本命令是 `go version`。如果 Agent 执行环境仍提示找不到 Go，可显式前置：

```bash
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run verify
```

### B3：Node/npm 依赖尚未安装

影响：Web typecheck/build 失败，CI 初次运行也可能没有 lockfile。

处理：

```bash
nvm use
npm install
npm run typecheck:web
npm run build:web
```

建议首次 `npm install` 后提交 `package-lock.json`，后续 CI 可改成 `npm ci`。

### B4：ARM64 真实设备不可访问

影响：Codex 可以完善脚本，但无法证明设备真的从 text mode 进入 Chromium Kiosk。

处理方式二选一：

1. 给 Codex 可用的 SSH 目标、账号和测试边界。
2. 不给设备权限，只要求 Codex 输出设备端手动验证步骤和风险记录。

### B5：设备没有稳定远程入口

影响：禁用 Display Manager 后，如果 Kiosk 黑屏，可能无法恢复。

处理：启动 Goal 前确认至少一种恢复通道可用：

- SSH 可登录。
- 串口控制台可用。
- 已知 root/sudo 密码。
- 能物理接键盘切 TTY。
- 能重刷系统镜像。

### B6：ARM64 系统源无法安装 Chromium/Xorg

影响：`install-device-deps.sh` 可能卡在 apt 或找不到 Chromium。

处理：

```bash
sudo apt update
apt-cache policy chromium chromium-browser xinit xserver-xorg
```

如果是 Ubuntu Snap 版 Chromium，需单独验证 Snap/Chromium 在 kiosk 场景可用；工业设备更建议 Debian/Armbian/Rockchip Debian 的原生 deb 包。

### B7：Xorg rootless 权限或 TTY 权限问题

影响：`xinit` 服务启动但屏幕黑屏，日志可能出现 Xorg 权限错误。

处理：让 Codex 在 Goal 中补充检测和文档：

```bash
cat /etc/X11/Xwrapper.config 2>/dev/null || true
id kiosk
ls -l /dev/dri /dev/input 2>/dev/null || true
```

必要时配置 `allowed_users=anybody` 或根据发行版要求调整 Xorg 权限。

### B8：`/run/user/<uid>` 不存在

影响：`XDG_RUNTIME_DIR` 指向不存在目录时，Chromium 或 X 会异常。

处理：让 Codex 在 kiosk 脚本或 systemd service 中加入运行时目录检查，或确认 `PAMName=login` 能创建用户 runtime dir。

### B9：构建产物缺失但安装脚本继续执行

影响：设备端 service 已启用，但 `/opt/orangecore/bin/orangecore-edge` 或 `/opt/orangecore/web/index.html` 缺失。

处理：Goal 中应把 `setup-textmode-kiosk.sh` 改成生产模式下构建产物缺失即失败，或显式支持 `--allow-missing-artifacts` 诊断模式。

### B10：Edge Service 就绪慢于 Chromium

影响：Chromium 打开页面时 Edge 还没准备好，用户看到错误页。

处理：Goal 中让 kiosk 启动脚本增加等待健康检查逻辑：启动 Chromium 前等待 `http://127.0.0.1:8080/api/health` 返回成功。

### B11：GitHub Actions 未绑定 GitHub 仓库

影响：CI 文件存在但无法证明可运行。

处理：

```bash
git remote -v
git branch -M main
git push -u origin main
```

推送后在 GitHub Actions 页面确认 workflow 运行结果。

### B12：Scope 膨胀

影响：Codex 可能顺手引入数据库、MQTT、Docker、UI 大改，导致 MVP 失控。

处理：Goal Prompt 必须明确“不做”范围，并要求所有偏离范围的想法只写入后续建议，不进入本轮实现。

### B13：本地存在 lockfile，CI 仍使用 npm install

影响：CI 与本地依赖解析可能不一致。

处理：已生成 `package-lock.json` 后，CI 使用 `npm ci`。本地验证也优先使用：

```bash
npm ci
npm run typecheck:web
npm run build:web
```

### B14：Edge 仅需本机访问却监听所有网卡

影响：Kiosk MVP 的 Edge API 可能被局域网访问，扩大调试面。

处理：生产 systemd 模板使用：

```ini
Environment=ORANGECORE_EDGE_ADDR=127.0.0.1:8080
```

开发机仍可按需用 `--addr :8080` 或环境变量显式暴露。

### B15：Kiosk 运行时目录不可用

影响：Chromium 可能因为 `XDG_RUNTIME_DIR` 缺失或权限错误启动失败。

处理：`orangecore-kiosk.service` 使用 `RuntimeDirectory=orangecore-kiosk` 与 `XDG_RUNTIME_DIR=/run/orangecore-kiosk`，并由启动脚本检查目录权限。

### B16：Chromium 被误以 root 启动

影响：违反 Phase 0 边界，且 Chromium sandbox 行为不可靠。

处理：`orangecore-kiosk-browser.sh` 在 UID 为 0 时直接退出；systemd 模板固定 `User=kiosk`。

### B17：设备端检查只提示 WARN，无法作为验收

影响：服务未启动、Web 产物缺失或 API 不通时仍可能被误认为通过。

处理：`scripts/arm64/check-device.sh` 已将默认 target、两个 systemd 服务 active、Edge 二进制、Web `index.html`、`/api/health`、`/api/device/status` 作为硬检查；显示设备节点和用户组保留为风险提示。

### B18：CI 打包逻辑与本地打包逻辑漂移

影响：本地验证通过，但 GitHub Actions 组装出的 Artifact 结构不同。

处理：CI 与本地都使用 `scripts/package-arm64.sh`。本地完整验证命令为：

```bash
PATH="/Users/tuanwa/.local/go/bin:$PATH" npm run verify
```

该命令会生成 `dist/orangecore-arm64-kiosk-mvp-linux-arm64-v<package.json version>.tar.gz`，可用 `tar -tzf` 检查包内结构。

### B19：设备端结果只停留在口头反馈

影响：真实 ARM64 验收无法复核，后续 Agent 难以判断是设备、驱动、service 还是文档问题。

处理：设备重启后执行：

```bash
sudo bash scripts/arm64/check-device.sh
sudo bash scripts/arm64/collect-acceptance-evidence.sh
```

第二个脚本会输出 `/opt/orangecore/docs/acceptance-evidence-*.md`，其中包含 systemd、API、日志和手工目视检查表。

### B20：把 SysV command state 当作物理反馈

影响：共享内存中的 `0/1` 只能证明 OrangeCore 命令路径，不能证明端子电压、继电器或执行器已经处于安全状态。

处理：安装后保持 `ORANGECORE_IO_ENABLED=false`，先验证 `/api/io/status` 的 SHM/peer/topology 只读状态。只有在生产负载隔离且确认 `0` 为安全 OFF 后，才启用最小地址白名单。ABI、模块或 segment 不匹配时必须 fail closed，不得以 root、修改 IPC 权限或更改 ftok 参数绕过。

## 3. 可以交给 Codex 在 Goal 内自动处理的点

以下问题不需要启动前手动解决，可以让 Codex 在 Goal 中修复：

- TypeScript 类型错误。
- Vite/Vue 构建错误。
- Go 编译错误。
- Go API 路由和静态文件托管问题。
- CI YAML 语法问题。
- systemd 模板一致性问题。
- Shell 脚本健壮性问题。
- README/PRD/设备文档不一致。
- 设备端检查脚本覆盖不完整。

## 4. 启动 Goal 前检查清单

```bash
git status
node --version
npm --version
go version
npm install
npm run typecheck:web
npm run build:web
npm run test:edge
npm run build:edge:arm64
```

如果本机没有 Go，也可以先让 GitHub Actions 做 Go 验证，但 Goal Prompt 里必须说明“本地缺 Go，允许通过 CI 验证 Go 部分”。

## 5. 一次性启动 Goal 的 Meta Prompt

将下面内容复制到 Codex APP 的 Goal 输入框：

```text
请基于当前仓库执行一个完整 Goal：Phase 0 - ARM64 TextMode Kiosk Boot MVP。

项目目标：
让 OrangeCore ARM64 嵌入式设备在不启动完整桌面 GUI 的情况下，从 systemd multi-user.target 启动，由 systemd 启动 Go Edge Service，再通过 xinit/Xorg 拉起 Chromium Kiosk，打开 http://127.0.0.1:8080，显示 OrangeCore Kiosk Demo。

请先阅读并遵守以下文件：
1. AGENTS.md
2. README.md
3. docs/PRD.md
4. docs/ARCHITECTURE.md
5. docs/ARM64_DEVICE_SETUP.md
6. docs/CODEX_GOAL_PHASE_0.md
7. docs/CODEX_GOAL_BLOCKERS_AND_STARTUP.md
8. docs/CODEX_APP_INITIALIZATION.md

本轮必须完成：
1. 检查并修复 Web Demo：Vue 3 + TypeScript + Vite，确保 npm run typecheck:web 和 npm run build:web 通过。
2. 检查并修复 Go Edge Service，确保 /api/health、/api/device/status、静态文件托管、诊断页逻辑正常。
3. 确保 Go Edge Service 能本地测试并能交叉编译 linux/arm64。
4. 检查并强化 deploy/systemd 下的 orangecore-edge.service 与 orangecore-kiosk.service。
5. 检查并强化 deploy/scripts/orangecore-kiosk-browser.sh，要求 Chromium 启动前等待 Edge /api/health 就绪。
6. 检查并强化 scripts/arm64/install-device-deps.sh、setup-textmode-kiosk.sh、check-device.sh。
7. setup-textmode-kiosk.sh 在生产模式下必须对缺失构建产物做硬失败，避免启用不可运行服务；如需要诊断模式，请显式提供参数。
8. 检查 GitHub Actions，确保 Web build、Go test、linux/arm64 package 三个阶段完整。
9. 如生成 package-lock.json，请提交并将 CI 中 npm install 改为 npm ci。
10. 更新 README、docs/ARM64_DEVICE_SETUP.md、docs/CODEX_GOAL_PHASE_0.md、docs/GITHUB_CI.md，保证文档与实际脚本一致。
11. 输出本地验证结果、CI 运行建议、设备端验证步骤、遗留风险和下一阶段建议。

严格边界：
- 不新增 MES 业务页面。
- 不新增登录/权限系统。
- 不引入数据库。
- 不引入 MQTT。
- 不引入 Docker/K3s。
- 不接真实 Modbus/OPC UA/串口/EtherCAT。
- 不接 AI 视觉推理。
- 不删除桌面环境，只允许禁用 Display Manager，并必须保留回滚说明。
- 不让 Chromium 以 root 用户运行。
- 不把 ARM64 设备当主开发机。

验证命令：
- npm run typecheck:web
- npm run build:web
- npm run test:edge
- npm run build:edge:arm64
- npm run verify

如果当前开发机缺少 Go 或 Node，请明确报告缺失原因，并尽可能通过 CI 配置和文档补齐；不要擅自扩大范围。

如果无法访问真实 ARM64 设备，请不要声称设备端验证已完成，只输出可复制执行的设备端验证步骤和检查命令。

最终交付：
1. 变更摘要。
2. 文件清单。
3. 测试结果。
4. 未完成或无法验证项。
5. ARM64 设备端执行步骤。
6. 建议提交信息。
```

## 6. 推荐提交顺序

```bash
git add .
git commit -m "chore: initialize arm64 textmode kiosk mvp"
```

Goal 完成后建议：

```bash
git add .
git commit -m "feat: complete phase 0 textmode kiosk mvp"
```
