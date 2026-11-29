# 项目结构与模块说明

- 设计依据：[DESIGN.md](DESIGN.md)
- 框架快照日期：2026-11-28
- 本次范围：**Solo** 与 **Team** 两种模式。Enterprise 能力（SSO/SCIM、强制 MFA、HA、Helm、KMS/HSM、专属实例）不在第一版范围内，框架中不建相应实现目录。
- 状态标记：**已完成** 表示框架中有可编译、可测试的代码；**占位** 表示目录和 `doc.go` 已建立，职责写明，尚未实现。

---

## 1. 仓库结构

```text
AIGate/
├── cmd/
│   ├── hub/                 Hub 入口，--role=control|gateway
│   └── agent/               Agent CLI 入口
├── internal/
│   ├── hub/                 中心控制面（Team 模式）
│   │   ├── settings/        进程配置：flag > 环境变量 > 默认值
│   │   ├── control/         控制面 HTTP 路由
│   │   ├── identity/        OIDC、magic link、会话              [占位]
│   │   ├── tenant/          租户、成员、角色、邀请              [已完成]
│   │   ├── consoleauth/     控制台 Cookie 会话                  [已完成]
│   │   ├── consoleweb/      控制台静态资源（嵌入二进制）        [已完成]
│   │   ├── device/          设备注册、配对、吊销                [占位]
│   │   ├── config/          Provider/Route/Profile 版本化发布   [占位]
│   │   ├── credentials/     供应商密钥信封加密                  [占位]
│   │   ├── catalog/         模型目录与能力                      [占位]
│   │   ├── usage/           用量账本、聚合、导出                [占位]
│   │   ├── quota/           预算、RPM/TPM、并发                 [占位]
│   │   ├── audit/           审计事件                            [占位]
│   │   └── billing/         席位与发票（后置）                  [占位]
│   ├── gateway/             数据面（无状态模型请求转发）
│   │   ├── server/          数据面 HTTP 路由                    [端点已注册，返回 501]
│   │   ├── auth/            ClientKey / 设备令牌认证            [占位]
│   │   ├── router/          模型别名到目标的路由                [占位]
│   │   ├── provider/        Provider 接口
│   │   │   ├── anthropic/   Anthropic-compatible 实现           [占位]
│   │   │   └── openai/      OpenAI Chat/Responses 实现          [占位]
│   │   └── usage/           UsageEvent 结构与校验               [已完成]
│   ├── agent/               本地 Agent（Solo 与 Team 共用）
│   │   ├── cli/             子命令分发                          [已完成]
│   │   ├── config/          Agent 配置、原子写入                [已完成]
│   │   ├── identity/        设备密钥对                          [占位]
│   │   ├── discovery/       发现本机编码 Agent                  [占位]
│   │   ├── adapters/        配置适配器接口                      [接口已完成]
│   │   │   ├── claudecode/  Claude Code 适配器                  [占位]
│   │   │   └── codex/       Codex 适配器                        [已完成]
│   │   ├── edge/            127.0.0.1 本地入口                  [已完成]
│   │   ├── syncclient/      Profile 同步类型                    [类型已完成]
│   │   ├── hubclient/       Hub 控制面 HTTP 客户端（注册/登录） [已完成]
│   │   ├── localsub/        本机订阅桥接（Phase 2）             [占位]
│   │   ├── updater/         签名更新（后续）                    [占位]
│   │   └── diagnostics/     doctor 与脱敏诊断包                 [占位]
│   ├── platform/            基础设施适配（Hub 与 Agent 共用的通用部分）
│   │   ├── httpx/           错误模型、稳定错误码、健康检查      [已完成]
│   │   ├── postgres/        连接池与租户上下文                  [占位]
│   │   ├── redis/           限流与缓存（可选）                  [占位]
│   │   ├── kms/             KEK 管理（KMS/Vault）               [占位]
│   │   ├── keychain/        OS 钥匙串                           [占位]
│   │   ├── otel/            遥测初始化                          [占位]
│   │   └── outbound/        出站 SSRF 策略                      [占位]
│   └── archtest/            依赖规则测试                        [已完成]
├── pkg/
│   └── protocol/            协议标识、能力矩阵、模型引用格式    [已完成]
├── migrations/
│   └── 0001_init.sql        Hub 初始结构、RLS                   [已完成，未在真实库执行]
├── web/                     Hub 管理台（React + TypeScript + Vite）
├── desktop/                 Agent 桌面客户端（Wails，独立 Go module）
│   ├── main.go, app.go      Wails 入口；app.go 把 internal/agent 能力绑定给前端
│   └── frontend/            Agent 界面（React + TypeScript + Vite）
├── deploy/
│   ├── docker/Dockerfile    Hub 镜像
│   └── compose/             自托管 Compose
├── .github/workflows/ci.yml CI
├── docs/
│   ├── DESIGN.md            设计文档（副本）
│   └── project-structure.md 本文档
├── go.mod
└── README.md
```

---

## 2. 入口与运行模式

### 2.1 Hub（`cmd/hub`）

同一个二进制，通过 `--role` 决定角色（DESIGN §4.4）：

| 角色 | 路由 | 说明 |
| --- | --- | --- |
| `control` | `/healthz`、`/api/v1/*`、`/agent/v1/*` | 控制面。默认 `:8080` |
| `gateway` | `/healthz`、`/v1/*` | 数据面。不暴露任何管理接口。 |

配置项：`--role`、`--listen`、`--database-url`、`--redis-url`，对应环境变量 `HUB_ROLE`、`HUB_LISTEN_ADDR`、`HUB_DATABASE_URL`、`HUB_REDIS_URL`。两个角色都必须配置数据库地址（数据面要写用量，控制面要写状态）。

### 2.2 Agent（`cmd/agent`）

CLI 子命令与 DESIGN §2.4 一致：`pair`、`status`、`doctor`、`agents`、`connect`、`disconnect`、`apply`、`rollback`、`proxy`、`update`、`logout`，外加 `help` 和 `version`。当前所有实际动作命令返回 `尚未实现`（退出码 1）。

### 2.3 Solo 与 Team 在代码中的落点

| 能力 | Solo | Team | 代码位置 |
| --- | --- | --- | --- |
| 模式枚举 | `solo` | `team` | `internal/agent/config` |
| Hub 地址 | 禁止配置 | 必填，http/https | `config.Config.Validate` |
| 本地入口端口 | 默认 4319，可改 | 同左 | `config.DefaultLocalEdgePort` |
| 配对 | 不需要 | `agent pair` | `cli`（占位） |
| 设备身份 | 本机生成 | 绑定 Hub 设备 | `agent/identity`（占位） |
| 本机订阅 | 可用 | 默认关闭，由 `allowedLocalModels` 控制 | `agent/localsub`（Phase 2） |
| 账本 | 本机 | 团队账本 | `gateway/usage`、`hub/usage` |

Hub 没有 Solo 角色，Solo 用户只运行 Agent。

---

## 3. 分模块说明

下表中“框架已完成”指当前提交中已有的代码和测试；“后续工作”括号内为 DESIGN §14.2 中的计划阶段。

### 3.1 Hub 控制面（`internal/hub`）

| 模块 | 设计职责（DESIGN 章节） | 框架已完成 | 后续工作 |
| --- | --- | --- | --- |
| `settings` | 进程配置（§4.4） | 解析 `--role`、`--listen`、`--database-url`、`--redis-url`；校验角色和必填数据库地址；4 个单元测试 | 无 |
| `control` | 控制面路由（§9.2、§9.3） | 注册 `/healthz`；`/api/v1/`、`/agent/v1/` 返回 501；测试确认控制面不暴露模型端点 | 接入各业务路由（Phase 0 起逐步替换 501） |
| `identity` | OIDC、magic link、会话（§5.2） | 密码注册/登录（Argon2id）、会话链、refresh 轮换与重放检测、HS256 JWT、`/me`；OIDC 和 magic link 未实现 | 邮箱验证邮件、登录限流、OIDC（后续） |
| `tenant` | 租户、成员、角色、邀请（§5.1、§5.2） | 创建工作区、成员增删改、角色矩阵、邀请链接、最后 Owner 保护 | 自定义角色、租户删除（后续） |
| `device` | 设备注册、配对、吊销（§5.3） | 目录与职责说明；schema 已有 `devices`、`pairing_codes` | 配对、设备公钥、心跳、吊销（Phase 0 配对，Phase 1 吊销） |
| `config` | Provider/Route/Profile 版本化发布（§5.4） | 目录与职责说明；schema 已有 `providers`、`routes`、`agent_profiles` | 按 `tenant_id + revision` 发布签名 snapshot（Phase 0） |
| `credentials` | 供应商密钥信封加密（§5.5） | 目录与职责说明；schema 已有 `provider_credentials` | 信封加密、只写不读、掩码与指纹（Phase 0） |
| `catalog` | 模型目录（§5.1） | 目录与职责说明；schema 已有 `models` | 租户可见 `central/*` 目录（Phase 1） |
| `usage` | 用量账本与聚合（§5.6、§6.7） | 目录与职责说明；schema 已有 `usage_events`、`usage_daily` | 幂等落库、每日聚合、页面（Phase 0 最小记录，Phase 1 聚合） |
| `quota` | 预算与限额（§5.6、§6.6） | 目录与职责说明；schema 已有 `budgets`、`quotas` | RPM/TPM、硬限制、fail closed 策略（Phase 1） |
| `audit` | 审计事件（§5.6） | 目录与职责说明；schema 中 `audit_events` 只允许查询和追加 | 管理动作审计、导出（Phase 1） |
| `billing` | 席位与发票（§5.7） | 目录与职责说明 | 后置，不在第一版范围 |

### 3.2 数据面（`internal/gateway`）

| 模块 | 设计职责（DESIGN 章节） | 框架已完成 | 后续工作 |
| --- | --- | --- | --- |
| `server` | 请求路径、端点注册（§6.1、§9.1） | 注册 `/v1/messages`、`/v1/messages/count_tokens`、`/v1/chat/completions`、`/v1/responses`、`/v1/models` 和 `/healthz`；均返回 501；测试确认不暴露 `/api/v1`、`/agent/v1` | Phase 0 实现 Anthropic Messages 与 count_tokens；Phase 1 实现 OpenAI Chat 与 Responses |
| `auth` | ClientKey 与设备令牌认证（§6.2） | 目录与职责说明 | 认证、作用域、模型范围（Phase 0） |
| `router` | 别名到目标的路由、回退（§6.3） | 目录与职责说明 | 单目标（Phase 0）；优先级、权重、回退（Phase 1） |
| `provider` | 供应商接口（§6.4、§6.9） | `Provider` 接口（`ID`、`Protocol`）；`anthropic`、`openai` 子包占位 | Anthropic 供应商（Phase 0）；OpenAI 供应商（Phase 1） |
| `usage` | UsageEvent 字段与不变量（§6.7） | `Event` 结构体（租户、设备、模型、token、费用、状态等字段）；`Validate` 强制 `source=hub` 只能 `verified`、`source=local` 只能 `self_reported`，并要求 `tenant_id` 与幂等键；`Recorder` 接口；1 个单元测试（覆盖多组断言） | 异步 outbox 写入（Phase 0） |

### 3.3 本地 Agent（`internal/agent`）

| 模块 | 设计职责（DESIGN 章节） | 框架已完成 | 后续工作 |
| --- | --- | --- | --- |
| `cli` | 子命令（§2.4、§7.2） | 11 个子命令和 `help`、`version`；未知命令退出码 2；未实现命令退出码 1 并提示“尚未实现”；4 个测试 | 逐个替换为真实实现，顺序见第 6 节 |
| `config` | Agent 自身配置（§2.1、§7.2） | `Mode`（`solo`、`team`）；`Config` 结构；`Validate` 按模式检查 `hubUrl` 和端口；`DefaultPath`；`Load`；`Save`（临时文件 + fsync + rename）；3 组测试 | 无 |
| `identity` | 设备密钥对、签名、吊销（§5.3、§7.1） | 目录与职责说明 | Ed25519 密钥与配对签名（Phase 0） |
| `discovery` | 发现编码 Agent（§7.3） | 目录与职责说明 | Claude Code、Codex 只读检测（Phase 0） |
| `adapters` | 适配器统一接口（§7.3、§7.4） | `Adapter` 接口（`ID`、`Detect`、`Inspect`、`Plan`、`Apply`、`Verify`、`Rollback`）；`InstallState`、`CurrentConfig`、`ChangeSet`、`AppliedState`、`RestoredState`；`Status` 枚举（applied、drift、failed、unsupported） | 接口可按需调整 |
| `adapters/claudecode` | Claude Code 适配器（§7.3） | 占位 | `settings.json` 读写、Anthropic 协议（Phase 0） |
| `adapters/codex` | Codex 适配器（§7.3） | 可备份/写入/校验/回滚 `config.toml`，生成 model catalog；支持未登录 ChatGPT 的 Responses 接法 | 配置漂移提示、更多版本兼容 |
| `edge` | 127.0.0.1 统一入口（§7.5） | 校验 LocalEdgeToken；OpenAI Responses/Chat 同协议透传；SSE 逐块转发 | 协议转换、多供应商路由、用量上报（后续） |
| `syncclient` | Profile 同步（§7.7） | `Profile` 结构，JSON 字段与 §7.7 一致（`profileId`、`mode`、`allowedLocalModels` 等） | 轮询 ETag/revision、结果上报（Phase 0） |
| `hubclient` | 访问 Hub 控制面 API（§9.2） | 注册、登录的 HTTP 客户端，解析 Hub 错误模型 | `/me`、令牌刷新、设备配对接口（后续） |
| `localsub` | 本机订阅桥接（§7.6） | 目录与职责说明 | Claude Code 订阅，feature flag（Phase 2） |
| `updater` | 签名更新（§7.8） | 目录与职责说明 | 签名校验、分阶段发布（待排期） |
| `diagnostics` | doctor 与诊断包（§7.1、§7.9） | 目录与职责说明 | doctor（Phase 0），脱敏诊断包（Phase 1） |

### 3.4 平台层（`internal/platform`）

| 模块 | 设计职责（DESIGN 章节） | 框架已完成 | 后续工作 |
| --- | --- | --- | --- |
| `httpx` | 统一错误模型（§9.4） | `ErrorBody` 与 `WriteError`；稳定错误码常量（`auth_failure`、`model_not_found`、`quota_exceeded`、`rate_limited`、`unsupported_conversion`、`provider_unavailable`、`config_drift` 等）；`Healthz`；`NotImplemented`；2 个单元测试 | 请求 ID 注入（Phase 0） |
| `postgres` | 连接池与租户上下文（§8.2） | 连接池、启动时执行嵌入的 SQL 迁移 | `SET LOCAL app.tenant_id` 事务封装（Phase 0） |
| `redis` | 限流与缓存（§6.6） | 目录与职责说明 | 令牌桶，所有键带 `tenant_id`（Phase 1） |
| `kms` | KEK 管理（§5.5） | 目录与职责说明 | KMS/Vault 接口（Phase 0） |
| `keychain` | 设备私钥存放（§7.1、§10.2） | go-keyring 实现，保存 refresh token | 设备私钥（Phase 0） |
| `otel` | 遥测（§6.8） | 目录与职责说明 | trace、指标、结构化日志初始化（Phase 1） |
| `outbound` | 出站 SSRF 策略（§6.9、§10.4） | 目录与职责说明 | 拒绝回环、私网、metadata，拨号时校验 IP（Phase 0，供应商调用前必须就位） |

### 3.5 公共协议（`pkg/protocol`）

| 模块 | 设计职责（DESIGN 章节） | 框架已完成 | 后续工作 |
| --- | --- | --- | --- |
| `protocol.go` | 协议标识（§6.4） | `Protocol` 类型与四个常量（Anthropic Messages、OpenAI Chat、OpenAI Responses、Gemini generateContent）；`Valid` | Gemini 实现（Phase 2） |
| `capability.go` | 能力矩阵，跨协议显式受限（§1.4、§6.4） | `Check(from, to, features...)`：同协议直通允许；跨协议默认拒绝并返回 `unsupported_conversion`；允许列表为空 | 按供应商逐条添加可转换子集（Phase 1 起） |
| `modelref.go` | `central/<alias>` 与 `local/<id>` 命名空间（§2.3、§6.4） | `ParseModelRef` 拒绝缺少前缀、未知命名空间、空名和含空白或斜杠的名称；`String`；测试覆盖 | 无 |

`pkg/protocol` 不依赖 `internal`，也不依赖任何供应商 SDK。

### 3.6 数据库（`migrations/0001_init.sql`）

- 覆盖 DESIGN §8.1 的全部表：租户、身份、成员、邀请、设备、配对码、Agent Profile、供应商、密钥、模型、路由、路由目标、ClientKey、用量明细、日聚合、预算、限额、价格目录、审计。
- 全局表：`users`、`user_identities`、`price_catalog`。其余表带 `tenant_id`。
- 子表用组合外键 `(tenant_id, parent_id)` 绑定父表，防止跨租户引用。
- 16 张租户表启用 `ENABLE` 和 `FORCE ROW LEVEL SECURITY`，策略为 `tenant_id = current_setting('app.tenant_id', true)`；未设置时查询无结果。
- `audit_events` 只有 SELECT 和 INSERT 策略，没有 UPDATE 和 DELETE 策略。
- `usage_events` 的 `(source, trust)` 组合由 CHECK 约束强制，与 `gateway/usage.Event.Validate` 一致。
- **未验证**：本机没有运行中的 PostgreSQL（Docker 守护进程未启动），SQL 尚未在真实数据库执行。

### 3.7 管理台（`web/`）

- React 19 + TypeScript + Vite。依赖通过 `npm install` 安装，锁文件已生成。
- 左侧导航与 DESIGN §2.4 的 8 个页面一致：开始使用、供应商、模型与路由、设备、用量、预算、审计、设置。页面内容为占位。
- `npm run build`（类型检查 + 构建）已通过。
- 开发时 `/api` 代理到 `localhost:8080`。

### 3.8 部署与 CI

| 文件 | 内容 |
| --- | --- |
| `deploy/docker/Dockerfile` | 多阶段构建，运行时使用 distroless 非 root 镜像；一个镜像两个角色 |
| `deploy/compose/docker-compose.yml` | `postgres:16`、可选 `redis`（profile）、`hub-control :8080`、`hub-gateway :8081`；TLS 由外部反向代理负责 |
| `.github/workflows/ci.yml` | `test` 矩阵（Ubuntu、Windows、macOS）；`lint`（gofmt、vet、golangci-lint）；`race`（Ubuntu）；`web`（npm ci、build） |

- **未验证**：Docker 镜像未构建；GitHub Actions 未运行；golangci-lint 未在本机运行。

### 3.9 依赖规则守卫（`internal/archtest`）

用 `go/parser` 扫描导入，强制三条规则（DESIGN §13）：

1. `cmd/hub`、`internal/hub`、`internal/gateway` 不得导入 `internal/agent`。
2. `cmd/agent`、`internal/agent` 不得导入 `internal/platform/postgres`、`internal/platform/redis`、`internal/hub`、`internal/gateway`。
3. `pkg` 不得导入 `internal`。

违反任一规则时 `go test ./...` 失败。

---

## 4. 本次框架的决策与偏离

| 项 | 决策 | 原因 |
| --- | --- | --- |
| 仓库位置 | 新建 `C:\repository\AIGate`，不在 `AIGateway` 内 | DESIGN §0、§13：新仓库，独立发布和数据库 |
| 目录名与 module 名 | `github.com/kuangjm123/AIGate`（与 GitHub 仓库一致） | 便于 `go get`、CI 与发布 |
| 编程语言与依赖 | Go 1.27；当前已引入 pgx、go-keyring、x/crypto | 后续按 DESIGN 继续引入 sqlc、goose 等 |
| 同步包命名 | `agent/syncclient`，不叫 `sync` | 避免与标准库 `sync` 冲突 |
| 配置包命名 | Hub 进程配置在 `hub/settings`，声明式配置在 `hub/config` | 两者含义不同，避免混淆 |
| 数据面的数据库依赖 | 两个角色都要求 `database-url` | 数据面写用量（DESIGN §6.7），控制面写状态 |
| 错误码 | 在 `platform/httpx` 集中定义 | 与 DESIGN §9.4 对齐，所有角色共用 |
| Enterprise 能力 | 不建目录，`identity` 只写 OIDC 与 magic link | 第一版只做 Solo 与 Team |
| 设计文档 | 复制到 `docs/DESIGN.md` | 让仓库自包含。DESIGN 引用的 `central-gateway-local-agent.md` 不在此仓库中 |

---

## 5. 本次验证

| 检查 | 结果 |
| --- | --- |
| `gofmt -l .` | 无输出（已自动格式化一处） |
| `go vet ./...` | 通过 |
| `go test ./...` | 全部通过（含架构守卫） |
| `npm run build`（web） | 通过 |
| `hub --role=control` 启动 | `/healthz` 200；`/api/v1/tenants` 501；`/v1/messages` 404 |
| `hub --role=gateway` 启动 | `/healthz` 200；`/v1/messages` 501；`/api/v1/tenants` 404 |
| 未配置 `HUB_DATABASE_URL` | 启动失败并给出明确错误 |
| `agent help`、`agent version` | 正常输出 |
| `agent connect`（未实现） | 退出码 1，提示“尚未实现” |

**未验证**：`go test -race`（本机 Go 工具链为 `windows/386`，race 需在 CI 的 Ubuntu 上运行）；SQL 迁移在真实 PostgreSQL 中执行；Docker 镜像构建；三平台 Agent 行为。

---

## 6. 下一步：Phase 0 实施顺序

对应 DESIGN §14.2 的 Walking Skeleton 验收：新机器安装 Agent → 配对 → 连接 Claude Code → 请求经 Hub 成功 → 用量可见。

1. **数据库**：接入 pgx 与迁移工具，在本地 PostgreSQL 上执行 `0001_init.sql`，补充跨租户集成测试（DESIGN §8.2 是发布门禁）。
2. **Hub 数据面**：`platform/postgres`（租户上下文）、`gateway/auth`（ClientKey）、`platform/outbound`（出站策略）、`gateway/provider/anthropic`，实现 `/v1/messages` 与 `/v1/messages/count_tokens`，用量写入 `gateway/usage`。
3. **Hub 控制面**：`hub/device`（配对和设备公钥）、`hub/config`（发布 Profile）、`hub/credentials`（KMS 接口与开发密钥），替换 `/agent/v1/` 的 501。
4. **Agent**：`agent/identity` 与 `platform/keychain`、`agent/discovery`、`agent/adapters/claudecode`、`agent/edge`、`agent/syncclient`，然后实现 `pair`、`connect`、`proxy`、`doctor`、`status`。
5. **端到端**：Claude Code 指向 `127.0.0.1`，请求经 Hub 成功，用量入库可查询；补充 Agent 适配器的 golden file 测试（Windows、macOS、Linux 路径）。

Phase 1（Team MVP）再加入成员邀请、设备吊销、Codex 适配器、OpenAI 协议、路由与预算、审计和回滚（`disconnect`、`apply`、`rollback`）。
