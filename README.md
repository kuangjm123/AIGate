# AIGate

中心多租户模型网关（Hub）+ 本地助手（Agent）。设计依据见 [docs/DESIGN.md](docs/DESIGN.md)，
目录与模块说明见 [docs/project-structure.md](docs/project-structure.md)。

Go module 名为 `github.com/kuangjm123/AIGate`，与 GitHub 仓库保持一致。

## 当前状态

框架阶段（Phase 0 之前）：入口可编译运行，接口和数据模型已定义，业务端点返回
`501 not_implemented`。第一版只覆盖 **Solo** 与 **Team** 模式，Enterprise 能力不在范围内。

## 常用命令

```powershell
go build ./...
go test ./...
go run ./cmd/hub --role=control --database-url postgres://user:pass@localhost:5432/aigate
go run ./cmd/agent help
```

Hub 角色：

- `--role=control`：控制面（`/api/v1/*`、`/agent/v1/*`），默认 `:8080`
- `--role=gateway`：数据面（`/v1/*`），不暴露管理接口

Agent 版本号通过链接参数注入：

```powershell
go build -ldflags "-X github.com/kuangjm123/AIGate/internal/agent/cli.Version=0.1.0" ./cmd/agent
```

前端管理台（Hub 控制台）：

```powershell
cd web
npm install
npm run dev   # http://localhost:5173，/api 代理到 Hub
```

控制台已实现：登录/注册、创建工作区、工作区切换、成员与角色管理、邀请链接。

- 角色：Owner、Admin、Billing、Viewer 可登录；Member 提示使用 Agent 客户端。

### 单二进制包含控制台

控制台构建产物会嵌入 Hub 二进制，`go run ./cmd/hub` 同时提供页面和接口：

```powershell
.\scripts\build-console.ps1     # 或 .\scripts\build.ps1 生成 bin/hub.exe
go run ./cmd/hub --role=control --listen=127.0.0.1:8080 `
  --database-url "postgres://aigate:devpass@localhost:5432/aigate?sslmode=disable"
```

打开 `http://localhost:8080` 就是控制台。没构建前端时，页面会提示“控制台尚未构建”。

开发时仍可用 Vite 热更新（端口 5173，`/api` 代理到 Hub）：

```powershell
cd web
npm run dev
```

### 配置

- 控制台来源：`HUB_CONSOLE_ORIGIN`，默认 `http://localhost:5173`，用于 Cookie 的 Origin 校验和邀请链接。单端口部署时设为 `http://localhost:8080`。
- 代理目标：`VITE_API_TARGET`，默认 `http://localhost:8080`，仅 Vite 开发模式使用。
- 会话：HttpOnly + SameSite=Lax Cookie，8 小时滑动、7 天绝对上限。
- 邀请链接 7 天有效、只能使用一次；接受时要求登录账号已验证邮箱且与邀请邮箱一致。


Agent 桌面客户端（Wails，`desktop/`，独立 Go module，直接调用 `internal/agent`）：

```powershell
cd desktop
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1   # 仅首次
wails dev                                                    # 开发模式
wails build -platform windows/amd64                          # 产物：build/bin/aigate-agent.exe
```

客户端包含会话、路由、用量三个模块（内容待实现）。右上角注册和登录已接入 Hub：

- 注册字段：工作邮箱、密码、名字，密码至少 12 位。
- 登录字段：工作邮箱、密码。
- 访问令牌只存在 Go 进程内存；refresh token 存在系统钥匙串，重启后自动恢复登录。
- 登出会吊销服务端会话并删除钥匙串条目。

前端绑定 `desktop/frontend/src/wailsjs` 由 `wails generate module` 生成，修改
`desktop/app.go` 的导出方法后需要重新生成。

桌面端已包含：

- **供应商页**：添加/编辑本机供应商，API Key 只写入系统钥匙串，界面只显示是否已保存。
- **接入页**：检测本机 Codex / Claude Code，选择供应商和模型后一键接入；接入后由桌面进程内的
  Local Edge 转发，关闭桌面端会恢复 Codex 原配置（保留 `[model_providers.aigate]` 表）。

Codex 里始终只有一个 provider `AIGate`，多个供应商通过模型前缀区分：

```
ds/deepseek-v4-pro      → 用 ds 的 base_url 和 Key
ds2/deepseek-flash      → 用 ds2 的 base_url 和 Key
```

本地 edge 按 `provider/model` 选择供应商，再把前缀去掉后转发给上游。接入页选「全部供应商」
时，目录会包含所有 Responses 供应商的模型；选单个供应商时只包含该供应商。

`agent ui` 会用当前 Go 的 `GOOS/GOARCH` 构建，并自动设置
`WAILS_DEV_ALLOWED_HOSTS=wails.localhost`。如果直接运行 `wails dev` 遇到
`Host "wails.localhost:34115" is not an allowed host`，先确认 Wails 是 64 位版本：

```powershell
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
```

32 位的 Wails 会编译出 386 的 WebView2 应用，启动时可能报 `The parameter is incorrect`。

### 本机接入 Codex（不登录 ChatGPT）

第一阶段只做同一协议转发：Codex 使用 OpenAI Responses，上游也必须是 Responses
（例如 DeepSeek）。Agent 在 `127.0.0.1` 启动 Local Edge，Codex 配置里只出现本机
token，供应商 API Key 存在系统钥匙串。

```powershell
go build -o bin/agent.exe ./cmd/agent

# 1. 配置供应商；key 从标准输入读取，不写进配置文件
"sk-..." | .\bin\agent.exe provider add deepseek `
  --base-url https://api.deepseek.com `
  --model deepseek-flash `
  --api-key-stdin

# 2. 接入 Codex；Local Edge 没在跑时会自动拉起
.\bin\agent.exe connect codex --provider deepseek --model deepseek-flash

# 3. 查看状态、断开
.\bin\agent.exe status
.\bin\agent.exe disconnect codex
```

行为说明：

- `connect` 会先备份 `$CODEX_HOME/config.toml`（默认 `~/.codex/config.toml`），再写入
  `model_provider = "aigate"` 和 `[model_providers.aigate]`，并生成 `aigate-models.json`。
- 断开或 `agent proxy` 正常退出时恢复接入前的顶层字段；`[model_providers.aigate]`
  表保留，避免 Codex 历史对话报 `Model provider aigate not found`。
- 恢复配置后需要重启 Codex 才会切回原 provider。
- Codex 当前只接受 `wire_api = "responses"`；`openai_chat` 供应商暂不能用于 Codex。
- 若 Codex 仍提示登录，可在 `config.toml` 顶层手动加 `forced_login_method = "api"`；
  本工具默认不写这一行，避免影响已有的 ChatGPT 登录。
- 前台调试 Local Edge 可运行 `.\bin\agent.exe proxy`；日志在
  `%APPDATA%\aigate\logs\edge.log`，接线状态在 `%APPDATA%\aigate\codex-state.json`。


### 本地开发：数据库与 Hub

```powershell
$env:POSTGRES_PASSWORD = "devpass"
docker compose -f deploy/compose/docker-compose.yml up -d postgres

cd C:\repository\AIGate
go run ./cmd/hub --role=control --listen=127.0.0.1:8080 `
  --database-url "postgres://aigate:devpass@localhost:5432/aigate?sslmode=disable"
```

Hub 启动时会自动执行 `migrations/` 下尚未应用的迁移。开发环境未设置 `HUB_JWT_SECRET`
时会生成临时密钥，重启后已签发的令牌失效；生产环境必须显式设置。

桌面端默认连接 `http://127.0.0.1:8080`，可用 `HUB_URL` 环境变量覆盖：

```powershell
$env:HUB_URL = "http://127.0.0.1:8080"
cd cmd/agent
go run . ui
```

自托管部署见 [deploy/compose/docker-compose.yml](deploy/compose/docker-compose.yml)。
