# Phase 0 ARM64 TextMode Kiosk MVP

Updated: 2026-07-08T10:41:22.177Z
Workspace: /Users/tuanwa/ws/30_labs/embedded/oc-arm64-kiosk-mvp
Target agent: Codex (codex)

## Plan

请基于当前仓库继续执行 Phase 0：ARM64 TextMode Kiosk Boot MVP。

背景：当前项目已经完成基础初始化，包含 Vue/Vite Web Demo、Go Edge Service、systemd 模板、ARM64 设备脚本、PRD/架构/设备配置文档和 GitHub Actions。

优先读取：
1. AGENTS.md
2. README.md
3. docs/PRD.md
4. docs/ARCHITECTURE.md
5. docs/ARM64_DEVICE_SETUP.md
6. docs/CODEX_GOAL_PHASE_0.md

下一步任务：
1. 在开发机安装/确认 Go 与 Node 环境后运行 npm install。
2. 运行 npm run typecheck:web 与 npm run build:web，修复前端构建问题。
3. 运行 npm run test:edge 与 npm run build:edge:arm64，修复 Go 构建问题。
4. 检查 .github/workflows/ci.yml 是否可以在没有 lockfile 的初始仓库中正常运行。
5. 在 ARM64 设备上按 docs/ARM64_DEVICE_SETUP.md 执行设备端验证。
6. 将真实设备型号、OS、Chromium 包名、服务状态填入文档验收记录。

边界：不要扩展 MES 业务，不要引入数据库/MQTT/Docker/K3s/OTA，不要删除桌面环境，只禁用 Display Manager 并保留回滚路径。

当前已知限制：本地 macbookM5 工作区中执行 go test 失败，原因是 go 命令不存在：/bin/bash: go: command not found。请在有 Go 环境的机器或 CI 中完成 Go 验证。

## Implementation contract

- Work from this plan in small, reviewable steps.
- Keep edits scoped to the requested task and existing project conventions.
- Run focused verification before handing work back.
- Update .ai-bridge/agent-status.md with files touched, checks run, results, blockers, and review notes.
- Save the final review diff to .ai-bridge/implementation-diff.patch when practical.
- Append notable execution events to .ai-bridge/execution-log.jsonl when the implementation agent supports logging.
