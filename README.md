# Minecraft-Server-Proxy

Minecraft Java 版 TCP 和基岩版 UDP 代理，内置中文网页控制台和 HTTP API。基于 [layou233/ZBProxy](https://github.com/layou233/ZBProxy) 的 `dev-next` 分支开发。Java 版支持规则路由、地址重写和 SOCKS 上游，基岩版支持独立 UDP 端口、RakNet 转发与服务器流量统计。

[启动与配置](MANAGEMENT.zh-CN.md) · [HTTP API](MANAGEMENT.zh-CN.md#http-api) · [上游项目](https://github.com/layou233/ZBProxy) · [Apache-2.0](LICENSE)

![控制台深色主题截图，使用本地模拟数据](docs/overview.png)

截图来自本地模拟环境。[服务器管理](docs/servers.png) · [登录页面](docs/signin.png) · [白霜主题](docs/light.png) · [手机布局](docs/mobile.png)

## 控制台

| 页面 | 可用功能 |
|---|---|
| 运行概览 | 查看在线会话、运行时长、上下行流量和近 1 小时、24 小时或 7 天的在线趋势 |
| [服务器管理](MANAGEMENT.zh-CN.md#服务器管理) | 添加、编辑、启停、删除服务器，复制地址。Java 版按域名转发，基岩版按 UDP 端口转发 |
| 玩家管理 | 搜索会话、查看客户端 UUID 和来源地址、断开连接、分配玩家专属线路 |
| 流量统计 | 查看 Java 版玩家流量及基岩版服务器流量 |
| 访问控制 | 增删黑白名单，切换白名单验证 |
| 代理设置 | 修改全局人数上限、专属线路和服务器列表 MOTD |
| 事件日志 | 查看近期登录、断开和管理操作 |

控制台使用 Go embed 打包，浏览器直接访问同一进程。前端无需单独部署，无 CDN、Node.js 或数据库依赖。支持白霜、深海和跟随系统三种主题选择。

## 从源码运行

安装 Go 1.20 或更高版本，在仓库根目录运行。启动脚本将询问本次管理密码，请使用至少 16 个字符的独立强密码。

**Windows PowerShell**

```powershell
go build -trimpath -o launch/Minecraft-Server-Proxy.exe ./cmd/msp
.\launch\start-managed.cmd
```

**Linux / macOS**

```bash
go build -trimpath -o launch/Minecraft-Server-Proxy ./cmd/msp
bash launch/start-managed.sh
```

打开 [http://127.0.0.1:8080/](http://127.0.0.1:8080/) 登录。启动脚本使用自身所在目录存放配置和管理状态。没有配置文件时，会创建默认 Hypixel 路由，在所有网卡监听游戏端口 25565。初始白名单关闭，请在开放端口前配置访问控制。

部署到远程主机时，管理端只允许回环监听。在本机运行 `ssh -N -L 18080:127.0.0.1:8080 user@server`，再打开 [本机转发地址](http://127.0.0.1:18080/)。

## 配置

基岩版需要启用管理和 `ManagedDomain`。在「服务器管理」中选择基岩版，填写上游地址和端口，再分配玩家端口。新版客户端还需为游戏域名配置 [NetherNet HTTPS 信令](MANAGEMENT.zh-CN.md#nethernet)，用于服务器列表和加入协商。WebRTC 数据由双方直接协商，旧版 RakNet 使用 UDP 转发。详见[基岩版配置](MANAGEMENT.zh-CN.md#基岩版)。

- 直接运行可执行文件时，通过 `MSP_ADMIN_PASSWORD` 启用管理。未设置管理密码时只运行代理，管理端名单、上限和统计均不生效。
- 监听地址使用 `MSP_ADMIN_LISTEN`，默认 `127.0.0.1:8080`。管理状态路径使用 `MSP_ADMIN_STATE`，默认 `Minecraft-Server-Proxy-management.json`。
- 基础路由读取 `Minecraft-Server-Proxy.json`。设置 `Outbounds[].Minecraft.ManagedDomain` 并将游戏入口指向该出站后，可在后台管理子域名转发。服务器列表保存在管理状态文件中，改动对新连接即时生效。静态出站保持原有行为。
- 不会自动读取或迁移旧文件和旧环境变量。首次启用管理且状态文件不存在时，名单和统计从空开始，白名单默认关闭。升级后请先核对访问控制再开放游戏端口。
- 玩家名和 UUID 来自客户端。在线人数按已建立的代理会话统计，不能用于确认账号身份。开启实时统计后，Minecraft 登录会话改用带计数的转发路径，无法同时使用 Linux splice 零拷贝。

## 开发与测试

```bash
go test ./management
go vet ./...
go build -o Minecraft-Server-Proxy ./cmd/msp
python3 tests/management_e2e.py ./Minecraft-Server-Proxy
python3 tests/panel.py ./Minecraft-Server-Proxy
```

前端源码位于 [management/web](management/web)。编辑后重新构建 Go 可执行文件即可。网页测试需要 Python Playwright 及 Chromium，也可通过 CHROME 指定浏览器路径。测试生成临时配置，采用本机模拟连接，不需要登录游戏。上游完整测试包含依赖公共 DNS 的用例，详见[测试说明](MANAGEMENT.zh-CN.md#源码与验证)。

## 致谢与许可

本项目为 [ZBProxy](https://github.com/layou233/ZBProxy) 的独立 fork，沿用 [Apache License 2.0](LICENSE)。玩家管理功能在 Go 中独立实现，接口设计参考 [Minecraft-Speed-Proxy](https://github.com/AllesUgo/Minecraft-Speed-Proxy/blob/master/WebAPI.md)。本项目与 Mojang、Microsoft 和 Hypixel 无隶属关系。
