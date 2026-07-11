# BL237 N2161 数字输出控制

本文定义 OrangeCore `0.3.1` 对 BL237 官方 `iolibn` 驱动的接入边界、HTTP API、安全约束和现场验收流程。

## 1. 范围

- 只支持 N2161 的 16 路 `DO_PNP`：`DO1=1000` 至 `DO16=1015`。
- 支持单路开关、有限轮次流水灯和全部关闭。
- 不支持 DI、AI、AO、Modbus、OPC UA 或任意共享内存地址读写。
- 页面显示的是共享内存中的命令状态，不是继电器、电压或负载的独立电气反馈。

`全部关闭` 是软件命令，不是硬件急停。安全回路、急停、接触器和负载隔离必须在 OrangeCore 之外实现。

## 2. 数据路径

```text
Vue GUI
  -> localhost HTTP API
  -> Go Edge IOController（白名单、串行化、流水灯状态机）
  -> Linux SysV shared memory
  -> 厂商 iolibn
  -> N2161 DO_PNP
```

Go Edge 直接附加 `iolibn` 创建的 SysV 共享内存，不执行 `/usr/sbin/ion`，也不直接操作串口或 SPI。仓库中的 `bl237/ion` 仅用于核对厂商 ABI；安装包不得包含或覆盖以下内容：

- `/usr/sbin/ion`
- `/usr/sbin/iolibn`
- `/etc/systemd/system/iolibn.service`
- `bl237/ion` 源码

## 3. ABI 契约

已确认的 `bl237-n2161-shm-v1` 契约如下：

| 项目 | 值 |
|---|---|
| key 生成 | `ftok("/usr", 1)`；不能把某台设备计算出的 key 写死 |
| segment size | `429792` bytes |
| `MAX_NODE_NUM` | `33` |
| `sizeof(mode_info_t)` | `13024` bytes |
| `sizeof(sub_info_t)` | `3220` bytes |
| 目标模块 | slot 1，`N2161`，16 路 `DO_PNP` |
| 地址 | `1000-1015`，`reg_len=1` |
| 数据 | ARM64 little-endian、对齐的 32 位 `chan_data` |

ABI v1 使用的最小字段偏移：

| 结构 | 字段 | offset |
|---|---|---|
| `mode_info_t` | `is_reg` / `is_start` / `sub_num` | `4` / `5` / `6` |
| `mode_info_t` | `sub_io` | `8` |
| `mode_info_t` | `slot_id` / `io_status` / `io_name` | `12896` / `12910` / `12913` |
| `sub_info_t` | `io_type` / `io_num` / `chan_mode` | `0` / `1` / `2` |
| `sub_info_t` | `reg_len` / `start_addr` / `chan_data` | `4` / `8` / `20` |

这些常量由 Go fixture 单元测试锁定；CI 必须运行 `TestIOLibNABIContract`，并以 `CGO_ENABLED=0 GOOS=linux GOARCH=arm64` 编译 Edge。

当前开发设备快照中的 segment 权限是 `0666 root:root`。因此 `orangecore` 用户无需 root 或 `CAP_IPC_OWNER` 即可附加，但这也意味着其他本地进程可能写入同一 segment。设备必须保持专用终端边界，不能运行不受信任的本地程序。若厂商固件把权限收紧，OrangeCore 必须进入 `unavailable`，不得通过 root 运行 Edge、修改 segment 权限或增加特权来绕过。

Edge 在允许写入前必须同时验证 segment 大小、结构边界、模块名、模块状态、通道类型、通道数、地址和步长。任何一项不匹配都返回 `abi_mismatch`，并保持写入关闭。厂商升级后，即使 key 没有变化，也必须重新执行 ABI 和物理验收，不能只修改配置来跳过检查。

### Segment 生命周期

`After=iolibn.service` 只保证两个 unit 同时启动时的顺序，不表示共享内存已经就绪。Edge 必须允许 segment 晚到，并以降级状态继续提供 Kiosk 页面。

Edge 在 IO enabled 时使用独立后台监视器检查 transport，不依赖 GUI 是否正在轮询。每次后台检查和写操作都要确认当前 key 对应的 `shmid` 仍与已附加对象一致。发现 peer 消失、`EIDRM`、`EINVAL`、新 `shmid` 或 ABI 变化时，控制器必须：

1. 停止流水灯并拒绝新写入。
2. 在同一控制锁内分离旧 segment。
3. 重新查找并只在完整 ABI 校验通过后附加。
4. 若 IO 已明确启用，先执行一次全 OFF；正在运行的流水灯必须以 faulted 结束，不能跨 control epoch 继续。

禁用状态只允许只读观察。进程退出、驱动恢复和全 OFF 都只能提供软件层的尽力而为保证；进程被 `SIGKILL`、系统掉电或驱动失效时，不能保证物理输出已经关闭。

## 4. 配置

安装包只安装 `/opt/orangecore/config/io.env.example`，不会自动创建有效的 `io.env`，所以全新安装默认禁止 IO 写入。仓库也忽略 `config/io.env`，不要提交现场有效配置：

```ini
ORANGECORE_IO_ENABLED=false
ORANGECORE_IO_FTOK_PATH=/usr
ORANGECORE_IO_FTOK_PROJECT_ID=1
ORANGECORE_IO_OUTPUTS=1000-1015
ORANGECORE_IO_EXPECTED_MODULE=N2161
```

现场确认负载已隔离且 `0` 为安全 OFF 后，才可创建有效配置：

```bash
sudo cp /opt/orangecore/config/io.env.example /opt/orangecore/config/io.env
sudoedit /opt/orangecore/config/io.env
sudo chown root:orangecore /opt/orangecore/config/io.env
sudo chmod 0640 /opt/orangecore/config/io.env
sudo systemctl restart orangecore-edge.service
```

只把 `ORANGECORE_IO_ENABLED` 改为 `true`。地址白名单应缩小到已经接入安全测试负载的通道；不要改变 ftok 或模块字段来消除 `abi_mismatch`。

## 5. HTTP API

所有接口只由本机 Edge 服务提供。写接口固定生成地址和值，不接受共享内存 key、slot、原始地址、点号地址或字节偏移。

用户界面和操作文档统一称为“流水灯测试”。为兼容已经部署的 `0.3.0` 客户端，HTTP 路径 `/api/io/chaser`、`GET /api/io/status` 中的字段 `chaser` 以及错误码 `chaser_running` 继续保留；它们只是后端内部兼容名，本阶段不做破坏性 API 改名。

### `GET /api/io/status`

返回驱动、配置、16 路命令状态和流水灯进度。稳定字段包括：

```json
{
  "enabled": false,
  "feedback": "command_only",
  "transport": {
    "kind": "sysv-shm",
    "state": "ready"
  },
  "outputs": [{"id": "do-01", "address": 1000, "commandValue": false}]
}
```

`transport.state` 只允许 `ready`、`unavailable`、`abi_mismatch`。只有完整读取成功时 `commandValue` 才是 `true/false`；transport 不可用或 ABI 不匹配时必须返回 `null`，GUI 显示 `UNKNOWN`，不得把未知状态显示成 OFF。`enabled=false` 且 `state=ready` 只表示 segment、peer 与拓扑检查可读，不单独证明附加 peer 的进程身份或物理 IO 在线，更不代表可以写入。

### `PUT /api/io/outputs/{id}`

只允许 `do-01` 至 `do-16`：

```json
{"value": true}
```

请求串行执行，写入后重新读取命令状态。流水灯运行时返回 `409 chaser_running`，前端不能做乐观更新。请求体必须使用 `Content-Type: application/json`。

### `POST /api/io/chaser`

```json
{
  "outputs": ["do-01", "do-02", "do-03"],
  "intervalMs": 500,
  "cycles": 3
}
```

- 请求体必须是 JSON；使用 `{}` 可采用全部默认值，空请求体不被接受。
- `outputs` 省略时使用全部允许通道。
- `intervalMs` 范围为 `250-2000`。
- `cycles` 范围为 `1-20`，不支持无限循环。
- 每一步先关闭上一通道，再打开下一通道；在 OrangeCore 是唯一共享内存 writer 的前提下，任意时刻最多命令一路为 ON。

### `DELETE /api/io/chaser`

幂等停止流水灯，并等待全部允许通道归零。

### `POST /api/io/all-off`

取消流水灯并把全部允许通道写为 `0`。该操作无需 GUI 二次确认，但仍不是硬件急停。

安全优先：`ORANGECORE_IO_ENABLED=false` 时任何接口都不能写共享内存，包括 all-off。这里的“始终可用”只表示 IO 已启用且 transport ready 时，即使流水灯正在运行或控制器处于可恢复 `faulted` 状态，all-off 仍具有最高控制优先级。

### 错误

| HTTP | code | 含义 |
|---|---|---|
| `400/405` | `invalid_request` | ID、参数、请求体或 HTTP method 无效 |
| `403` | `io_disabled` | 未经设备配置启用写操作 |
| `409` | `chaser_running` | 流水灯占用控制器 |
| `502` | `io_write_failed` | 共享内存命令写入或回读失败 |
| `503` | `abi_mismatch` | 共享内存 ABI、模块身份或固定拓扑不匹配 |
| `503` | `io_unavailable` | segment、peer、模块运行态或 control epoch 当前不可用 |

### 触控界面与状态同步

- 19 寸、1920x1080 触控面板是主要操作基准；单路 DO 使用稳定的大尺寸卡片网格，常用命令使用通用图标和短标签，不依赖 hover。
- 主要触控目标不小于 `56px`。关键安全动作保留清晰文字，图标按钮提供可访问名称，状态不能只依靠颜色区分。
- 页面必须使用顺序轮询读取 `/api/io/status`，前一次请求结束后再发起下一次，避免重叠响应覆盖新状态。
- 单路写入期间卡片显示 pending，但不预先切换 ON/OFF；只有 Edge 完成共享内存写入和回读后，才使用返回的 `commandValue` 更新。
- 流水灯运行时，DO 卡片、当前通道和进度均以服务端返回的 `outputs` 与兼容字段 `chaser` 为准。页面刷新或 Chromium 恢复后重新读取完整状态，不以浏览器缓存覆盖 Edge。
- `commandValue` 是共享内存命令态，不是物理反馈。`null` 必须显示 UNKNOWN；轮询失败时保留未知/离线提示，不得沿用旧值冒充实时状态。

## 6. systemd 与权限边界

`orangecore-edge.service` 使用以下策略：

- `After=iolibn.service`，但不设置 `Requires=`，厂商驱动失败时 Edge 和 Kiosk 仍能降级运行。
- 不设置 `PrivateIPC=true`，否则 Edge 会进入独立 IPC namespace，看不到宿主机的 SysV segment。当前现场 systemd 245 不识别 `PrivateIPC=`，因此 unit 采用默认 host IPC namespace，并由设备检查直接比较 Edge 与 `iolibn` 的 `/proc/<pid>/ns/ipc`。
- `EnvironmentFile=-/opt/orangecore/config/io.env`，文件不存在不是启动错误。
- 继续以非 root 的 `orangecore` 用户运行，不添加 IPC capability。
- 不由 OrangeCore 安装、启停、重启或修改厂商 `iolibn.service`。

生产服务只监听 `127.0.0.1:8080`。写接口同时拒绝非 loopback `Host`、跨站 `Origin` 和危险接口的非 JSON 请求，以降低 localhost CSRF 与 DNS rebinding 风险；无 `Origin` 的本机维护命令仍可使用。当前 MVP 没有多用户鉴权，这些检查不能替代认证。不能把 IO API 改为监听所有网卡，也不能直接通过反向代理暴露到现场网络；需要远程控制时必须先设计身份认证、授权、审计和重放保护。

IO enabled 期间，`ion set`、其他调试程序和第三方进程不得同时写这一 `0666` segment。Edge 内部互斥锁只能串行化 OrangeCore 自己的请求，不能约束外部 writer。

后续若增加 systemd syscall 过滤，必须保留 SysV IPC 所需的 `shmget`、`shmat`、`shmdt` 和 `shmctl`。`PrivateTmp=true`、`ProtectSystem=full` 与当前接入兼容。

## 7. 现场验收

### 7.1 零写入预检

保持 `ORANGECORE_IO_ENABLED=false`：

```bash
sudo systemctl is-active iolibn.service
sudo systemctl show orangecore-edge.service -p After -p Requires
sudo systemctl cat orangecore-edge.service | grep PrivateIPC || true
curl -fsS http://127.0.0.1:8080/api/io/status
sudo orangecore-kiosk-check
```

验收结果必须是 `enabled=false`、`kind=sysv-shm`、`state=ready`。这个状态只证明只读 SHM/peer/topology 检查通过；仍要单独确认 `iolibn.service` active，并使用物理指示灯或万用表确认预检期间没有输出变化。

### 7.2 受控写入

1. 断开生产执行器，只连接指示灯、万用表或其他已确认安全的测试负载。
2. 明确记录 `0/OFF` 的电气含义和通道清单。
3. 启用最小地址白名单，先逐路执行 ON/OFF 并观察实体结果。
4. 执行 3 轮、500 ms 流水灯，确认任意时刻最多一路开启。
5. 中途停止、刷新页面并重启 Edge，确认状态恢复且最终全 OFF。
6. 收集 `sudo orangecore-kiosk-collect-evidence` 输出，并补充人工电气验收记录。

共享内存回读只验证命令路径。物理结果必须由现场人员观察，不能用 API 状态替代。

### 7.3 2026-07-11 悬空端子联调记录

本次由现场确认 16 路 DO 均未连接任何负载，因此临时启用完整白名单 `1000-1015`。OrangeCore `0.3.1` 实机结果：

- 16 路逐路执行 ON/OFF，Edge 快照与厂家只读命令值均同步通过。
- 全 16 路执行 1 轮、250 ms 流水灯，共 16 步；任一快照最多一路 ON，结束后全部 OFF。
- 19 寸触控界面完成单路安全确认、写后同步、流水灯启动/实时通道高亮/停止与全部关闭验证。
- `1920x1080` 和 `1024x768` 均无页面滚动、控件裁切或小于 56 px 的主要触控目标。
- 最终 `chaser.state=idle`，16 路 `commandValue=false`，厂家命令读回全部为 `0`。

端子悬空时无法确认输出电压、极性或带载行为。以后接入任何负载，都必须重新执行 7.2 的人工电气验收。

## 8. 禁用、回滚与 segment 恢复

正常禁用前先请求软件全 OFF，然后关闭写入：

```bash
curl -fsS -X POST http://127.0.0.1:8080/api/io/all-off || true
sudo sed -i 's/^ORANGECORE_IO_ENABLED=.*/ORANGECORE_IO_ENABLED=false/' /opt/orangecore/config/io.env
sudo systemctl restart orangecore-edge.service
curl -fsS http://127.0.0.1:8080/api/io/status
```

若 Edge 或驱动异常，先通过硬件急停、断开执行器电源或现场隔离确保安全，不要把失败的 `all-off` 当作已经断电。之后保持 `io.env` 为 disabled，再安装上一版本 OrangeCore 包。回滚不得覆盖或降级厂商驱动。卸载包时，维护脚本会在停止 Edge 后把有效配置改名为 `io.env.disabled-on-remove`，防止重新安装后意外恢复写权限。

只有在物理负载已隔离、Edge 与 `iolibn` 都停止、且确认目标 key/size/shmid 无误后，才可由现场管理员清理损坏的 segment。禁止在安装脚本或运行时自动执行 `ipcrm`。恢复顺序固定为：隔离负载、停止 Edge、停止 `iolibn`、核对并删除唯一目标 segment、启动 `iolibn`、验证新 ABI、以 IO disabled 启动 Edge。完成零写入预检后才能重新启用。
