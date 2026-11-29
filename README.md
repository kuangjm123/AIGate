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
