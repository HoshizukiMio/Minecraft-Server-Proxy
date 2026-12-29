# Minecraft-Server-Proxy 3.5.0 使用说明

本项目是 [layou233/ZBProxy](https://github.com/layou233/ZBProxy/tree/5570a6aec577aefebe7704e1919732428111e5e7) 的独立 fork，基于 dev-next 提交 5570a6a。保留上游 Apache-2.0 许可证。管理功能用 Go 独立实现，接口设计参考 [Minecraft-Speed-Proxy WebAPI](https://github.com/AllesUgo/Minecraft-Speed-Proxy/blob/master/WebAPI.md)。中文管理后台和 API 随 Go 程序一起启动。

## 第一次运行

1. 解压至独立、可写的目录。程序只读取 `Minecraft-Server-Proxy.json` 作为路由配置。不要和另一个实例共用数据文件或监听端口。
2. Windows x64 双击 `start-managed.cmd`。Linux x86-64 解压 tar.gz 后进入目录，运行 `./start-managed.sh`。根据提示为本次启动设置一个至少 16 个字符的强密码，输入时不回显。每次用脚本启动时重新指定密码。
3. 打开 [网页控制台](http://127.0.0.1:8080/) 并输入启动时设置的密码，API 使用同一地址的 /api/ 路径。若缺少 `Minecraft-Server-Proxy.json`，程序会生成默认 Hypixel 路由并在所有网卡监听游戏端口 25565。首次启用管理时，白名单关闭、全局人数不限。如需限制访问，请先在防火墙限制游戏端口，添加玩家并启用白名单后再开放。
4. 在网页中查看会话、流量、名单、代理设置及事件日志，也可用下方 API 示例。结束运行时按 Ctrl+C。要通过面板配置游戏服务器，请按下方说明启用子域名转发。

### PowerShell 示例

在同一台电脑的第二个 PowerShell 窗口运行以下命令，输入启动时设置的密码。

```powershell
$base = 'http://127.0.0.1:8080/api'
$secret = Read-Host 'API password' -AsSecureString
$body = @{ password = [System.Net.NetworkCredential]::new('', $secret).Password } | ConvertTo-Json
$login = Invoke-RestMethod -Method Post -Uri "$base/login" -ContentType 'application/json; charset=utf-8' -Body $body
Remove-Variable body,secret
$headers = @{ Authorize = $login.token }
(Invoke-RestMethod -Uri "$base/get_online_users" -Headers $headers).online_users | Format-Table
Invoke-RestMethod -Uri "$base/get_traffic" -Headers $headers | ConvertTo-Json -Depth 5
```

需要白名单时，将下例的 Alice 改成实际玩家名，再执行。启用会影响所有受管理的 Java 版 Minecraft 出站。

```powershell
Invoke-RestMethod -Method Post -Uri "$base/add_whitelist_user" -Headers $headers -ContentType 'application/json' -Body '{"username":"Alice"}'
Invoke-RestMethod -Uri "$base/enable_whitelist" -Headers $headers
Invoke-RestMethod -Uri "$base/get_whitelist" -Headers $headers
```

### 服务部署

| 环境变量 | 行为 |
|---|---|
| MSP_ADMIN_PASSWORD | 未设置或空时管理功能全部关闭，直接运行程序且未设置对应变量时即为此模式。设置后打开管理，去掉首尾空白后长度至少 16 字节。使用独立强密码，避免写入仓库或命令历史。 |
| MSP_ADMIN_LISTEN | 默认 127.0.0.1:8080，必须是回环 IP 和端口，例如 [::1]:8080。 |
| MSP_ADMIN_STATE | 默认工作目录中的 Minecraft-Server-Proxy-management.json。需要对父目录有写权限，目录必须已存在。 |

管理端只识别上表中的三个变量，在进程启动时读取。启用管理时，如果指定的状态文件不存在，程序会新建空名单和统计记录，白名单默认关闭。不会自动读取、迁移或删除旧文件。升级后请先核对访问控制。

启动脚本会询问密码，服务部署请直接运行程序。管理接口使用本机 HTTP，未配置跨域访问和 TLS。需要远程管理时，可在管理电脑使用 `ssh -N -L 18080:127.0.0.1:8080 user@server`，访问本机 18080 端口。不要将管理端口直接暴露到公网。若使用容器，请注意回环地址属于容器自身。

## 服务器管理

如果部署已启用托管域名，打开「服务器管理 → 添加服务器」。填写显示名称、子域名前缀、目标域名或 IP 和目标端口。以 `mc.example.org` 为例，前缀填 `hypixel`，目标填 `mc.hypixel.net` 和 `25565`，保存后玩家可以连接 `hypixel.mc.example.org`。有 SRV 记录的目标可勾选优先使用 SRV，系统直连时优先尝试解析出的端点，失败时回退到填写的端口。

自建部署需要先设置通配 DNS 记录 `*.mc.example.org` 直连代理主机并开放 TCP 25565。启用管理密码，在基础配置中把游戏流量交给设置了 `ManagedDomain` 的 Minecraft 出站。以下示例使用单一入口，已有其他规则时请保留其访问控制和顺序。

```json
{
  "Services": [{"Name":"minecraft","Listen":25565}],
  "Router": {
    "Rules":[{"Type":"always","Sniff":["minecraft"],"Outbound":"managed"}],
    "DefaultOutbound":"RESET"
  },
  "Outbounds":[{"Name":"managed","Minecraft":{"ManagedDomain":"mc.example.org"}}]
}
```

- 一个实例使用一个小写托管域名。列表保存在 `MSP_ADMIN_STATE` 指定的管理状态文件中，按完整域名区分。静态规则不会自动导入。迁移前备份基础配置与管理状态，切换后在面板中添加原服务器。
- 子域名只支持一级前缀，保留 `admin`。不要将目标设为代理自身。启用表示允许转发，不代表上游在线。未知、已停用或已删除的地址均拒绝新连接。关闭管理时，托管出站也会拒绝连接。
- Java 版保存后，新连接和服务器列表查询立即使用新设置，现有会话不会断开。玩家专属线路只在匹配到已启用的入口后覆盖登录目标。Java 版全局 MOTD 和访问策略继续生效。

### 基岩版

1. 启用上述管理服务和 `ManagedDomain` 后，打开「服务器管理 → 添加服务器」，选择基岩版。新版还需按下方说明配置 NetherNet。已有未指定版本的服务器仍然使用 Java 版。
2. 填写名称和子域名前缀，例如 `pe`。目标域名或 IP 填基岩版服务器的实际地址，目标端口通常为 19132。原生基岩服或已启用基岩版入口的跨平台服均可。此功能不会将基岩版协议转换为 Java 版协议。
3. 玩家连接端口可选 1024 至 65535。确保该端口在主机防火墙和云安全组允许 UDP，容器部署时也需映射 UDP。面板从 19132 开始推荐未分配端口。启用后，玩家在游戏内分别填写地址 `pe.mc.example.org` 和端口 `19132`。
4. 再添加一个基岩服时可使用 `pe2.mc.example.org` 和端口 `19133`。同一 IP 上的基岩服按端口区分，域名只用于解析 IP。任何解析到同一 IP 的域名都可以访问该 UDP 端口。每条记录独占一个端口，停用后释放监听，删除后解除分配。

基岩版转发独立于 Java 版 TCP 路由。启用后监听所有可用网卡，使用系统 UDP 直连上游。查询包保留服务器描述和人数，若返回了 IPv4 与 IPv6 端口，代理会将它们改为玩家连接端口。更改目标、子域名、端口或版本，以及停用、删除时会清理该线路的 UDP 会话。若重启后端口被占用，面板会显示监听失败，可编辑为其他端口。

基岩版不解析登录身份。请在基岩服端设置认证、名单和人数限制。面板的玩家名、UUID、踢人、玩家专属线路、玩家黑白名单、人数上限、在线趋势、MOTD 覆盖和 SRV 选项适用于 Java 版。基岩版会话数从 RakNet 第二阶段握手响应开始统计，客户端停止发送数据后约 90 秒回收，可能与实际在线人数不同。发现查询和未完成握手的映射空闲 6 秒后回收。每个端口最多保留 512 个映射，进程总计最多 1024 个。每个端口每秒最多处理 100 个发现和初始握手请求。

基岩版 RakNet 流量按完整域名累计，包含成功转发的 UDP 负载和发现查询，不含 IP 与 UDP 头。删除或更名后历史流量仍保留在原域名下。两版合计用于概览和总流量显示。

### NetherNet

新版基岩客户端通过 [Mojang NetherNet 信令接口](https://mojang.github.io/bedrock-protocol-docs/guides/nether-net-onboarding-guide/) 查询服务器和协商加入。设置可选环境变量 `MSP_BEDROCK_LISTEN=127.0.0.1:18089` 后重启代理。该监听器只接受回环地址，与管理后台分开。上游必须在配置的目标端口提供有效的 HTTPS 信令服务。

在 Caddy 中为每个基岩服设置游戏域名和 TCP 端口，保留原始 Host。以下示例适用于默认端口 19132。使用其他端口时仅配置对应的 HTTPS 端口。请同时开放相应 TCP 端口，保留 UDP 端口供旧版客户端使用。

```caddyfile
pe.mc.example.org, https://pe.mc.example.org:19132 {
    reverse_proxy 127.0.0.1:18089
}
```

用 `curl https://pe.mc.example.org:19132/v1/join` 检查是否返回版本和人数。服务仅代理已启用基岩服的 GET 查询和 POST 加入请求。修改域名或玩家端口后需同步更新 HTTPS 入口。

要让 WebRTC 游戏流量也经过代理，在服务环境中配置 `MSP_BEDROCK_PUBLIC_IP` 为代理机对外可达的公网 IPv4，并允许 UDP 30200–30711 直达该机相同端口。重启后每次加入会临时分配一个中转端口，客户端仍使用原游戏入口。未设置该变量时仅转发信令。当前支持单一数据通道媒体段和公网 IPv4 UDP 上游候选地址，优先选择最高优先级的候选。最多同时分配 128 个会话，等待客户端 22 秒，接通后空闲 90 秒释放。实际中转的 WebRTC 负载与 RakNet 流量合并统计，不包括 HTTPS 请求。

中转只替换 ICE 网络候选地址，保留双方的身份断言和证书指纹。客户端和上游端到端加密，登录包里的 ServerAddress 仍由游戏客户端填写。若源站按该字段分服，代理域名可能进入默认大厅。服务器列表正常不代表已经进入指定房间。

## HTTP API

路径一律以 /api/ 开头。POST 使用 JSON，请求体最多 8192 字节，set_motd 最多 65536 字节。响应具有 status（同 HTTP 状态码）和 message。成功为 200，参数错误 400，认证失败 401，未找到 404，方法错误 405，限流 429，持久化失败 500。所有时间戳使用 Unix 秒。

除登录外均需请求头 `Authorize: <token>`，也支持 `Authorization: Bearer <token>`。令牌保存在内存中，有效期 3600 秒，重启后失效。每分钟失败 10 次会暂时限制登录，最多保留 128 个有效令牌。

| 方法 | 接口名 | 请求或返回 |
|---|---|---|
| POST | login | 提交 `{"password":"本次启动所设的密码"}`，返回 token、token_expiry_time |
| GET | logout | 注销当前令牌 |
| GET | get_online_users | online_users 与 max_users。每行有 session_id、username、uuid、ip、service、outbound、proxy_target、online_time_stamp、upload_bytes、download_bytes、current_proxy_flow、total_proxy_flow |
| POST | kick_player | `{"session_id":1}` 断开单个会话，或 `{"username":"Alice"}` 断开所有同名会话。返回 kicked。两项都给时须同时匹配 |
| POST | set_max_users | `{"max_users":50}`，-1 为不限，0 为暂停接受新登录 |
| GET | get_whitelist | whitelist_status、white_list |
| GET | enable_whitelist、disable_whitelist | 开启或关闭白名单 |
| POST | add_whitelist_user、remove_whitelist_user | `{"username":"Alice"}` |
| GET | get_blacklist | black_list |
| POST | add_blacklist_user、remove_blacklist_user | `{"username":"Alice"}` |
| GET | get_user_proxies | user_proxies 内含 username、proxy_target_addr、proxy_target_port。多路由没有唯一默认目标，default_proxy 为空 |
| GET | get_servers | 返回 domain、按域名排序的 servers、各域名的 bedrock_sessions 及监听失败的 unavailable 域名列表 |
| POST | add_server | `{"server":{"name":"Hypixel","subdomain":"hypixel","address":"mc.hypixel.net","port":25565,"enabled":true,"srv":true}}` |
| POST | add_server | 基岩版示例 `{"server":{"name":"Bedrock","edition":"bedrock","subdomain":"pe","listen_port":19132,"address":"play.example.net","port":19132,"enabled":true,"srv":false}}`。端口冲突返回 409。Java 版 edition 可省略或填 java |
| POST | update_server | 传入 original（原子域名前缀）和完整 server 对象。可改名或通过 enabled 启停 |
| POST | remove_server | `{"original":"hypixel"}`。三种写操作均可附带 domain，更新和删除还可传入 previous（修改前的服务器对象）。子域名重复或配置冲突时返回 409 |
| POST | set_user_proxy | `{"username":"Alice","proxy_address":"mc.example.org","proxy_port":25565}`，覆盖该玩家登录时的目标及握手地址。仅授予可信管理员此权限 |
| POST | remove_user_proxy | `{"username":"Alice"}`，恢复 ZBProxy 原路由 |
| GET | get_traffic | players 按 Java 版玩家名统计，bedrock 按基岩版服务器域名统计，total 为两版合计。各项均含 upload_bytes 和 download_bytes |
| GET | get_logs | logs 为本次运行最近 500 条会话和管理事件，包含 timestamp、message |
| GET | get_start_time | start_time 与 now_time |
| POST | get_online_number_list | `{"start_time":0,"end_time":0,"granularity":"minute"}`，0 表示从最早记录查到现在，返回 user_numbers |
| GET | get_motd | 返回管理端设置的全局 motd 覆盖项，未设置时为 null |
| POST | set_motd | `{"motd":{"description":{"text":"Hello"}}}` 按顶层字段覆盖本地状态，motd 对象最多 30000 字节。传 `{"motd":null}` 恢复原配置和透传行为 |

## 统计与策略边界

- 在 `Router.Rules` 中启用 `minecraft` 嗅探并指向配置了 `Minecraft` 的出站。把 Minecraft 设置写在 `Services[]` 内会导致配置加载失败。普通 TCP 透传和服务器列表查询不计入玩家流量。原有访问控制先执行，管理黑名单优先于白名单。策略按玩家名忽略大小写，针对后续登录生效。要立即断开现有玩家，请另调 kick_player。
- 会话从代理向目标发送登录数据成功开始，包含等待服务器验证的连接。UUID 由客户端提供，旧协议可能为空。无法据此证明正版账号身份。连接数按会话计，同名连接可能有多条。全局上限含等待拨号的预留名额，已有出站限制同时有效。
- 流量为成功写入的应用层字节。上传含改写后发往上游的握手和登录包，下载为写回客户端的字节，不含 TCP/IP 包头和 PROXY Protocol 头。current_proxy_flow 为本次上下行之和，total_proxy_flow 含同名活跃与已结束会话。累计值不按月清零，不包含计费或配额逻辑。
- 为实时计数，管理模式的 Minecraft 登录连接使用带计数的读写路径，失去原生 Linux splice 零拷贝优化。未开启管理时保持原转发路径。未进行大规模压测。
- 策略变更立即写入独立状态文件，流量约每 15 秒保存一次，正常退出也保存。强制结束可能丢失最近一次快照之后的数据。每分钟采样在线人数，最多保存 7 天。minute、hour、day、week、month 分别按 60、3600、86400、604800、2592000 秒分组，取每组最高采样值及其时间，短连接可能不在采样中。文件包含玩家名，请限制读取权限，停机后备份。管理关闭时也不会执行此文件中的名单和人数限制。
- 接口参考 Minecraft-Speed-Proxy 的常用路径和字段，未验证第三方管理面板的完全兼容性。日志仅包含本模块事件，服务目标和 MOTD 沿用 ZBProxy 的多出站模型。浏览器只在当前标签页的 sessionStorage 保存登录令牌，请在公用电脑上主动退出。

## 源码与验证

源码包从根目录运行 `go build -o Minecraft-Server-Proxy.exe ./cmd/msp`（Linux 改为 `-o Minecraft-Server-Proxy`），本次构建使用 Go 1.24.0。管理代码位于 management/，接入点为 cmd/msp/main.go 和 protocol/minecraft/outbound.go。launch/ 中的启动脚本需放到对应可执行文件旁。

- `go test ./management` 覆盖并发名额、快照、令牌鉴权、数据回滚及本机监听限制。
- `python tests/management_e2e.py ./Minecraft-Server-Proxy.exe` 或 `python3 tests/management_e2e.py ./Minecraft-Server-Proxy` 在临时目录使用本机模拟客户端和上游，验证路由、会话管理、转发、逐字节计数、重启恢复。测试不需要连接公网 Minecraft 服务器。
- `go test ./...` 中上游的 TestSystemOutbound_DialContextWithSRV 依赖外部测试域名 dummy.launium.com，本次环境中原版与修改版均失败。可用 `go test -skip '^TestSystemOutbound_DialContextWithSRV$' ./...` 单独运行其余测试。
