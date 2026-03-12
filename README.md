# Go-LinkPlex

Go-LinkPlex 是一个正在演进中的 P2P 隧道实验项目。当前真正可用的主路径是：

`DHT peer 发现 + 候选交换 + UDP 打洞 + 单流可靠 UDP`

当前阶段里：

- `golinkplexd` 负责远端 responder 常驻
- `golinkplex-socksd` 负责客户端本地 SOCKS5 入口
- `golinkplex-chat` 用来做最小联通性测试
- `gateway/relay` 数据路由仍是占位
- 复杂 NAT、自愈保活、多路复用还在下一阶段

更多设计背景见：

- [docs/golinkplex/plan.md](/D:/godemo/GoLinkPlex/docs/golinkplex/plan.md)
- [docs/golinkplex/model.md](/D:/godemo/GoLinkPlex/docs/golinkplex/model.md)
- [docs/golinkplex/feishu-bitable-setup.md](/D:/godemo/GoLinkPlex/docs/golinkplex/feishu-bitable-setup.md)

## 仓库内命令

| 命令 | 作用 |
| --- | --- |
| `go run ./cmd/golinkplexd` | 启动远端 responder，接收 P2P 入站 `open` |
| `go run ./cmd/golinkplex-socksd` | 启动客户端本地 SOCKS5 入口 |
| `go run ./cmd/golinkplex-ui` | 启动本地配置页，生成两端命令 |
| `go run ./cmd/golinkplex-chat` | 最小聊天测试工具，用于验证 TCP 是否真的通过 P2P 隧道打通 |

## 核心概念

### 两端角色

- 客户端：本地启动 `golinkplex-socksd`
- 远端：目标机器启动 `golinkplexd`

它们不是同一个启动命令，两个都要启动。

### 监听字段是什么意思

| 字段 | 含义 | 常见示例 |
| --- | --- | --- |
| `SOCKS5 Listen` | 客户端本地代理监听地址 | `127.0.0.1:1080` |
| `客户端 UDP Listen` | 客户端用于打洞和数据复用的 UDP 端口 | `0.0.0.0:43100` |
| `Responder UDP Listen` | 远端用于打洞和接收入站 `open` 的 UDP 端口 | `0.0.0.0:43101` |
| `客户端 DHT Listen` | 客户端参与 DHT 发现使用的 UDP 端口 | `:0` |
| `Responder DHT Listen` | 远端参与 DHT 发现使用的 UDP 端口 | `:0` |

补充说明：

- `UDP Listen` 建议固定端口
- `DHT Listen` 当前可以使用 `:0` 自动分配
- `SOCKS5 Listen` 只存在于客户端机器

### Feishu 参数是什么意思

本项目把飞书多维表格当作外带候选交换通道使用。

| 参数 | 用途 |
| --- | --- |
| `GOLINKPLEX_FEISHU_APP_ID` | 飞书应用 ID，用于换取租户 token |
| `GOLINKPLEX_FEISHU_APP_SECRET` | 飞书应用密钥 |
| `GOLINKPLEX_FEISHU_APP_TOKEN` | 多维表格 app token，不是 `table_id` |
| `GOLINKPLEX_FEISHU_TABLE_ID` | 多维表格中的具体数据表 ID |

注意：

- 四项都填了才会进入 `Feishu Bitable + DHT`
- 少任意一项都会退回 `DHT-only`
- 不要把 `App Secret` 提交到仓库或发到公开聊天里

详细说明见 [docs/golinkplex/feishu-bitable-setup.md](/D:/godemo/GoLinkPlex/docs/golinkplex/feishu-bitable-setup.md)。

## 快速开始

### 1. 启动本地配置页

```powershell
go run ./cmd/golinkplex-ui -listen 127.0.0.1:18080
```

打开浏览器访问 `http://127.0.0.1:18080`，填好 peer、rendezvous、UDP、DHT 和飞书参数。

### 2. 远端启动 responder

在远端机器执行：

```powershell
$env:GOLINKPLEX_FEISHU_APP_ID="your-app-id"
$env:GOLINKPLEX_FEISHU_APP_SECRET="your-app-secret"
$env:GOLINKPLEX_FEISHU_APP_TOKEN="your-app-token"
$env:GOLINKPLEX_FEISHU_TABLE_ID="your-table-id"
go run ./cmd/golinkplexd `
  -local-peer peer-b `
  -remote-peer peer-a `
  -rendezvous peer-a:peer-b `
  -udp-listen 0.0.0.0:43101 `
  -dht-listen :0
```

### 3. 客户端启动 SOCKS5 入口

在客户端机器执行：

```powershell
$env:GOLINKPLEX_FEISHU_APP_ID="your-app-id"
$env:GOLINKPLEX_FEISHU_APP_SECRET="your-app-secret"
$env:GOLINKPLEX_FEISHU_APP_TOKEN="your-app-token"
$env:GOLINKPLEX_FEISHU_TABLE_ID="your-table-id"
go run ./cmd/golinkplex-socksd `
  -listen 127.0.0.1:1080 `
  -peer peer-b `
  -local-peer peer-a `
  -rendezvous peer-a:peer-b `
  -udp-listen 0.0.0.0:43100 `
  -dht-listen :0
```

建议顺序：

1. 先启动远端 `golinkplexd`
2. 再启动客户端 `golinkplex-socksd`

## 最小联通性测试

隧道启动后，建议先不要直接上真实业务，先跑最小聊天测试。

### 远端启动聊天服务

```powershell
go run ./cmd/golinkplex-chat -mode server -listen 127.0.0.1:19090 -name peer-b
```

### 客户端通过本地 SOCKS5 连过去

```powershell
go run ./cmd/golinkplex-chat -mode client -socks5 127.0.0.1:1080 -target 127.0.0.1:19090 -name peer-a
```

验证结果：

- 两边都能输入文字
- 回车后，对方终端会打印收到的内容
- 输入 `/quit` 可以退出

可以把它理解成：

- `golinkplexd + golinkplex-socksd` = 修路
- `golinkplex-chat` = 开车过路测试

## 常见问题

### 两边同时执行页面生成的命令就够了吗

不完全够。

页面生成的两条命令只是把“隧道层”启动起来：

- 远端 `golinkplexd`
- 客户端 `golinkplex-socksd`

启动后还需要有一个真正的业务连接去走这条路，比如：

- `golinkplex-chat`
- 浏览器通过 SOCKS5 访问远端 HTTP
- 其他通过 SOCKS5 的 TCP 客户端

### 为什么页面显示 `DHT-only`

通常表示四个飞书环境变量没有同时填完整。

### URL 里哪个值是 `Feishu Table ID`

如果你的飞书页面 URL 类似：

`https://xxx.feishu.cn/wiki/yyy?table=tble03fDTXbHkP7J&view=vewJQOKsxI`

那么：

- `table=tble03fDTXbHkP7J` 才是 `Feishu Table ID`
- `view=...` 当前不用填
- `app_token` 不在这个 URL 里，需要单独去 API 配置页获取

## 开发验证

```powershell
go test ./...
```

如果只想确认几个入口能编译：

```powershell
go test ./cmd/golinkplexd ./cmd/golinkplex-socksd ./cmd/golinkplex-ui ./cmd/golinkplex-chat
```
