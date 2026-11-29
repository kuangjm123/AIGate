# 绿地设计：中心多租户网关 + 本地助手

Status: proposal. Nothing on this page runs today. This page describes a new
product, not a refactor of the current AIGate repository.

本文讨论一个绿地产品：中心 Hub 负责团队级模型接入、租户、密钥、路由、预算、用量（租户用量及团队总用量）、会话监控  
和审计；本地 Agent 负责每台开发机上的 Agent 配置、本机订阅和本地代理、会话、个人用量。

//新系统使用独立仓库、独立数据模型和独立运行时，不导入当前 AIGate 的 JSON 配置、单进程控制台  
或本机 Agent 注入逻辑；当前项目只作为行为参考和需求来源。

中心侧暂称 Hub，本地侧暂称 Agent（本地助手）；文中“编码 Agent”指 Claude Code、
Codex 等第三方程序。产品名待定。

## 0. 关键决策

| 决策 | 选择 | 理由 |
| --- | --- | --- |
| 实现方式 | 新仓库，不直接复用当前 `internal/*` 的运行时和状态模型 | 避免继承单配置、单进程和缺失的租户边界 |
| 产品形态 | Hub + Agent | 中心不能改本机文件；本机能力必须留在本机 |
| 多租户 | 数据模型从第一天带 `tenant_id` | 后补租户字段最容易产生跨租户泄漏 |
| 凭据 | 供应商密钥在 Hub，设备密钥在 OS 钥匙串，Agent 只拿 loopback token | 任一层泄露都不扩散到另一层 |
| 部署 | 自托管 Docker Compose 优先，SaaS 后置 | 先验证团队价值，再承担 SaaS 运维 |
| 协议 | 原生端点 + 能力矩阵，跨协议转换显式受限 | 避免“万能转换”造成静默丢字段 |
| 商业 | 席位 + BYOK，不做公开 API 转售 | 与团队模型网关的定位一致 |

### 0.1 可行性结论

- **多租户可行，但边界不在本机文件。** Hub 只保存租户、设备、策略和声明式
  profile；本机 Agent 把 profile 映射成具体配置。中心不接收路径、文件内容或命令，
  因此不需要远程文件管理，也不会因为“改本机配置”而无法多租户。
- **登录/注册不是本机模块的必要部分。** Solo 不需要账号；Team/Enterprise 需要
  Hub 身份来隔离租户、成员和审计。生产优先 OIDC，邮箱 magic link 兜底，不自建
  密码注册/找回；设备身份与用户登录分开。
- **本机订阅只能作为本地能力。** Hub 无法可信执行本机订阅的配额，也不应该接收
  其凭据。Team 首发默认关闭，租户显式开启时只在本机使用，上报元数据标记
  `self_reported`，不作为硬预算或 SLA 依据。

## 1. 产品定义

### 1.1 一句话

给使用 Claude Code、Codex、Gemini CLI 等编码 Agent 的团队，提供一个统一的模型入口：
Hub 管团队模型、密钥、预算、用量和成员权限；Agent 管本机 Agent 配置、本机订阅和
本地代理。

### 1.2 目标用户

| 用户 | 需求 | 产品价值 |
| --- | --- | --- |
| 5–200 人的研发团队 | 统一模型、供应商和预算，减少每人手工配 Agent | 一个工作区、一台设备一次配对 |
| 平台/DevOps | 统一接入、限流、回退、用量归集 | 中心化策略和可审计的模型入口 |
| 安全/合规 | 密钥不散落、设备可吊销、审计可导出 | 凭据分层、租户隔离、元数据默认保留 |
| 个人开发者 | 本机多 Agent 统一配置、复用本机订阅 | 一个本机入口，不依赖中心 |

### 1.3 要解决的问题

- 每台电脑、每个 Agent 各有一套 JSON/TOML/YAML 配置，切换供应商靠手工编辑。
- 供应商密钥散落在个人电脑、Shell 环境变量和 Agent 配置文件里。
- 团队没有统一的模型访问、预算、限流、用量和审计视图。
- 本机订阅与 API Key 混用，个人订阅无法被团队看见，也不应该被上传。
- 传统中心网关如果要改本机配置，就会变成远程文件管理/RMM，信任边界过大。

### 1.4 设计原则

1. **Hub 永远不读写租户的本机文件。** 中心只接收声明式状态和元数据。
2. **Agent 是本机唯一写入者。** 每次写入展示 diff，保留回滚点和备份。
3. **一台设备只有一个稳定入口。** Agent 指向 `127.0.0.1`，不因供应商切换而改地址。
4. **凭据停留在自己的层。** 供应商密钥在 Hub，设备密钥在 OS 钥匙串，Agent 配置只放

   loopback 调用名。
5. **元数据优先。** 默认不保存 prompt/reply 正文；内容审计是显式开关。
6. **多租户从第一天开始。** 即使 MVP 只有一个工作区，schema、缓存键、审计和测试

   也必须带租户维度。
7. **协议原生。** 不在不支持的能力上做静默转换；不能转换就明确拒绝。

### 1.5 非目标

- 不做公开 API 转售、充值钱包、模型市场或竞价排名。
- 不做“共享订阅账号”或把个人订阅池化成团队供应商。
- 不做远程 shell、任意文件读写、RMM 或设备管理平台。
- 不做通用聊天 UI；Hub 的核心是模型接入与管理。
- 一期不做 MCP 网关、工具市场或 Agent 编排；先把模型接入和配置管理做稳。
- 不默认存储 prompt/reply；需要内容审计时单独开启。
- 不替代企业的身份提供商；OIDC/SSO 对接现有 IdP。
- 一期不做跨租户插件市场、复杂策略引擎和语义缓存。

### 1.6 与现有 AIGate 的关系

- 本设计是新产品，不把当前单进程 AIGate 升级成 Hub。当前项目继续作为单机产品
  保留，不强制迁移。
- 新仓库独立发布、独立数据库、独立安装包和配置目录；不读取当前 `config.json`，
  不共享 `internal/state` / `internal/console` 数据模型。
- 可复用的是需求、协议行为、适配器经验和测试样本；复用具体代码必须逐文件审查，
  不能把本机文件权限带进 Hub 进程。
- 迁移工具后置。若做，只提供一次性、只读导出和人工确认，不自动把本机订阅凭据
  搬到中心。

## 2. 产品设计

### 2.1 运行模式

| 能力 | Solo | Team | Enterprise |
| --- | --- | --- | --- |
| Hub | 不需要；只用本机 Agent | SaaS 或自托管 | 自托管/专属实例 |
| 身份 | 无需 Hub 账号 | OIDC + 邮箱邀请 | SSO + SCIM + 强制 MFA |
| 模型供应商 | 本机 API Key | 工作区 BYOK | 工作区/企业密钥库，KMS/HSM |
| 本机订阅 | 每个设备自己的登录，不经过 Hub | 默认关闭；租户显式启用后，凭据仅在本机，元数据可选上报 | 按策略禁用或只上报元数据 |
| Agent 配置 | 本机 Agent CLI | Agent 按 Hub profile 改写 | Agent + 设备策略 |
| 用量 | 本机账本 | 团队账本 + 设备/成员维度 | 团队账本 + 审计导出 |
| 计费 | 免费 | 按席位 + BYOK | 自托管许可 + 支持 |

Solo 不是“阉割的 Team”，而是一个独立的本地产品形态：不需要 Hub 也能完成 Agent
发现、配置写入、回滚和本机订阅。Team 才引入租户、成员、设备、预算和审计。

Solo 与 Team 的差别不在有没有本地 Agent，而在有没有 Hub 绑定。Solo 安装后直接
发现和接入 Agent，生成本机身份与 loopback token；Team 才需要 `pair`、租户策略和
设备吊销。下文未特别说明时，配对流程指 Team。

第一版只完成solo和team模式

### 2.2 角色与对象

| 对象 | 说明 |
| --- | --- |
| Tenant / Workspace | 团队隔离单位；供应商、路由、密钥、用量、审计都归属于它 |
| User | 全局登录身份，可属于多个租户 |
| Membership | 用户在租户内的角色：Owner、Admin、Member、Billing、Viewer |
| Device | 一台安装 Agent 的电脑；MVP 绑定一个租户；有公钥、系统、版本、最后在线时间 |
| AgentProfile | 某设备上某个 Agent 的期望状态：入口模式、模型目录、策略版本 |
| Provider | 租户级供应商配置：类型、base URL、区域、能力 |
| ProviderCredential | 租户供应商凭据；加密存储，只写不读回 |
| ModelAlias | 团队可见的模型名，例如 `smart`、`fast`、`claude-sonnet` |
| Route | 模型别名到多个目标模型的策略：优先级、权重、回退 |
| ClientKey | 发给设备或用户的调用密钥，带模型、预算、RPM/TPM、有效期 |
| UsageEvent | 一次请求的用量元数据：来源、设备、模型、token、费用、状态 |
| Budget / Quota | 租户/成员/密钥/模型级预算与限额 |
| AuditEvent | 管理动作、配对、密钥、配置、策略、支持访问 |
| PairingCode | 一次性设备配对码，短有效期，绑定用户和租户 |

### 2.3 Team 核心用户旅程（Solo 跳过 Hub 步骤）

以下是 Team 旅程。Solo 不创建工作区、不配对 Hub，安装后直接执行第 4–6 步的本地
部分；本机模型仍用 `local/*`，不存在中心模型。

1. **创建工作区。** Owner 用 OIDC 或邮箱登录，创建租户，邀请成员并分配角色。
2. **添加供应商。** Admin 添加 BYOK 供应商和密钥；密钥只显示一次，之后只有掩码和指纹。
3. **安装 Agent。** 成员在每台电脑安装 Agent，运行 `agent pair`，浏览器确认后设备

   绑定到租户。设备生成 Ed25519 密钥对，私钥进 OS 钥匙串。
4. **发现并连接编码 Agent。** Agent 展示将修改的 Claude Code/Codex 配置、当前值和

   回滚方式；用户确认后原子写入。
5. **合并模型目录。** Hub 下发租户可见的 `central/<alias>` 模型；租户启用本机

   订阅时，Agent 追加 `local/<id>` 模型；否则目录只含中心模型。两个命名空间
   隔离，中心模型不覆盖同名 local 模型。
6. **发起请求。** Agent 统一指向本机 `127.0.0.1`；`central/`* 走 Hub，`local/*`

   走本机订阅。
7. **查看用量和预算。** Hub 记录中心模型用量；Agent 默认只上报本机模型的元数据。
8. **离职/换机/吊销。** Admin 吊销设备或密钥；Agent 停止中心模型，用户可一键恢复

   接入前的 Agent 配置。

### 2.4 产品界面

**Hub Web Console：**

- Onboarding：创建工作区、连接身份提供商、添加第一个供应商。
- Providers：供应商、密钥、模型目录、健康检查。
- Models & Routes：模型别名、目标、回退、预算和访问范围。
- Devices：设备列表、配对、版本、最后在线、吊销。
- Usage：按成员/设备/模型/来源的用量、费用、导出。
- Budgets：租户/成员/密钥级预算和告警。
- Audit：管理动作、配对、密钥、配置、支持访问。
- Settings：角色、安全策略、数据保留、计费。

**Agent CLI：**

```text
agent pair           # 浏览器配对
agent status         # Hub、本机订阅、Agent 连接状态
agent doctor         # 检查配置、端口、凭据、版本
agent agents         # 发现本机 Agent
agent connect <id>   # 展示 diff 并接入
agent disconnect <id># 恢复接入前配置
agent apply          # 应用最新 profile
agent rollback       # 回滚最近一次应用
agent proxy          # 前台运行本地入口，便于调试
agent update         # 签名更新
agent logout         # 解除本机绑定
```

托盘/桌面应用后置，但不应成为唯一入口；CI、远程开发机和服务器上必须能只用 CLI。
CI 也可以直接用 ClientKey 调 Hub，不安装 Agent；本地 Agent 面向需要配置改写和
本机订阅的开发者电脑。

### 2.5 商业化假设

| 版本 | 对象 | 收费方式 | 边界 |
| --- | --- | --- | --- |
| Solo | 个人 | 免费 | 本机使用，无团队控制面 |
| Team | 5–200 人团队 | 按席位 + BYOK | 不做用量加价，不做公开 API 转售 |
| Enterprise | 企业 | 自托管许可 + 支持 | SSO/SCIM、审计导出、专属部署 |

后续可增加“托管密钥 + 用量加价”，但必须与 BYOK 分开计价，不能让 BYOK 用户为平台
供应商成本买单。

### 2.6 成功指标

- 首次成功请求时间：从创建工作区到第一个 `central/*` 请求完成。
- 配对成功率：开始配对到设备出现在 Hub 的比例。
- Agent 接入成功率：发现 Agent 到配置写入成功的比例。
- 周活跃设备数、每设备连接的 Agent 数、中心请求占比。
- 30 天团队/设备留存；第二个设备接入率。
- 用量对账误差、配额拒绝率、p95 网关额外延迟。
- 每 100 台设备的支持工单数；配置回滚成功率。

## 3. 参考与差异化

### 3.1 参考项目

详细 GitHub 快照、Stars、License 和逐项差距见
[中心网关 + 本地助手改造设计](central-gateway-local-agent.md)。本文只保留对绿地产品
有用的结论。

| 项目 | 可借鉴 | 不直接采用 |
| --- | --- | --- |
| LiteLLM | 虚拟密钥、预算、成本跟踪、提供商覆盖 | Python 生态重；没有本机 Agent 配置层 |
| Bifrost | Go 网关、团队预算、OIDC、低延迟 | 没有本机订阅和本机配置体验 |
| CliRelay | 编码 CLI 多租户、角色、审计、配额 | 中心导入 OAuth 凭据，和本地优先冲突 |
| Claude Code Router | 本机多 Agent 网关、Provider、日志、配额 | 没有中心租户和设备管理 |
| CC Switch | 桌面配置管理、原子写、备份、WebDAV/S3 | 单机工具，不是多租户控制面 |
| Toolport | 配置/MCP 扫描、漂移、密钥移入钥匙串 | 不是 LLM 网关 |
| Agent Router（原 Envoy AI Gateway） | 控制面/数据面分离、K8s 策略 | 基础设施型，不适合个人电脑 |

在本轮调研的公开项目中（快照日期 2026-11-28），没有找到一个项目同时完成中心
多租户、本机 Agent 配置改写和本机订阅桥接。最接近的组合是 CliRelay（中心）+
CC Switch / Claude Code Router（本机），但两者之间仍需要一层声明式配置协议。

### 3.2 绿地产品的差异化

- **Agent 原生**：不是通用 OpenAI 代理，配置和模型目录直接面向 Claude Code、Codex
  等编码 Agent。
- **本地优先凭据**：本机订阅和登录态不出设备；中心只收元数据。
- **一个本机入口**：所有 Agent 指向同一个 loopback 地址，切换供应商不改 Agent 配置。
- **团队控制面**：租户、成员、设备、密钥、预算、用量、审计从第一天设计。
- **可自托管**：先做 Docker Compose，再做 SaaS；企业可以拿数据驻留和审计。

### 3.3 为什么不直接 fork

| 候选 | 直接 fork 的代价 | 结论 |
| --- | --- | --- |
| LiteLLM / Bifrost / CliRelay | 中心能力成熟，但需要新增设备身份、声明式配置、本机适配器和本机订阅层；还要接受其生态、许可证和升级节奏 | 可借鉴，不作为底座 |
| CC Switch / Claude Code Router / Toolport | 本机能力成熟，但没有租户、成员、设备、预算、审计和多副本数据面 | 可作为适配器参考，不作为 Hub |
| 订阅转 API 项目 | 默认把订阅凭据集中到代理，与“凭据留在本机”的核心边界相反 | 不采用 |

绿地实现只需要一个薄的 Hub MVP 和一个本地 Agent；把两套成熟项目的边界拼起来，
比 fork 任一项目再拆掉其状态模型更可控。具体项目快照和差距见
[改造设计](central-gateway-local-agent.md)。

## 4. 总体架构

### 4.1 架构原则

- Hub 控制面和数据面分离：控制面写配置，数据面只读快照、处理模型请求、写用量。
- Hub 数据面无状态：租户配置按版本缓存，缓存键包含 `tenant_id + revision`。
- Agent 是本地边缘：负责协议、配置、本机订阅和离线降级。
- 中心下发期望状态，不下发文件内容、路径或命令。
- 跨协议转换必须查能力矩阵；不能保证语义时返回明确错误。
- 先做模块化单体，再按负载拆服务；不要从第一天堆微服务。

### 4.2 组件图

```mermaid
flowchart LR
  subgraph Device["开发者电脑"]
    CodingAgent["Claude Code / Codex / Gemini CLI"]
    LocalEdge["Local Edge 127.0.0.1"]
    Adapters["Agent Config Adapters"]
    LocalSub["本机订阅 / 本机 CLI"]
    Cli["Agent CLI / Tray"]
    CodingAgent -->|"native protocol"| LocalEdge
    Cli --> Adapters
    Adapters -->|"plan / apply / rollback"| CodingAgent
    LocalEdge -->|"central models"| Gateway
    LocalEdge -->|"local models"| LocalSub
    Cli -->|"pair / sync / status"| Control
  end

  subgraph Hub["中心 Hub"]
    Console["Web Console"]
    Control["Control API"]
    Gateway["Gateway Data Plane"]
    DB[("PostgreSQL")]
    Redis[("Redis optional")]
    KMS["KMS / Vault"]
    Objects[("Object Storage")]
    Console --> Control
    Control --> DB
    Control --> KMS
    Control --> Objects
    Gateway --> DB
    Gateway --> Redis
    Gateway --> KMS
    Control -->|"signed config snapshot"| Gateway
  end

  Gateway -->|"tenant provider credentials"| Providers["Provider APIs"]
```

关键点：

- Agent 的模型入口是 Local Edge，不是 Hub。Hub 不需要访问用户局域网或 home 目录。
- Local Edge 把 `central/<alias>` 和 `local/<id>` 合成一个稳定入口；Hub 只处理
  中心模型。
- Hub 控制面和数据面可以是同一代码库的两个角色，但生产环境分开进程/端口。
- 本地订阅不进入 Hub；Hub 只能接收 Agent 上报的元数据。

### 4.3 信任边界

| 边界 | 组件 | 信任假设 | 约束 |
| --- | --- | --- | --- |
| Hub 控制面 | Control API | 受信服务，持有租户配置 | 所有请求校验租户成员和角色 |
| Hub 数据面 | Gateway | 受信但最小权限 | 只处理模型请求，不暴露管理 API |
| 本地 Agent | Agent | Hub 眼中的不可信边缘 | 有本机文件权限；Hub 只能约束其上报内容 |
| 编码 Agent | Claude Code 等 | 第三方程序 | 配置格式和行为由它自己决定 |
| 模型供应商 | Provider | 外部不可信服务 | 响应、错误和重定向都不可信 |
| 本机 OS 用户 | 用户/本地进程 | 同用户进程不视为强隔离 | loopback token 防误用，不防同用户恶意软件 |

### 4.4 部署形态

**一期自托管：**

```text
reverse proxy / TLS
  ├─ hub-control  (Web + Control API)
  ├─ hub-gateway  (data plane)
  ├─ postgres
  └─ redis        (optional, rate limits/cache)

external: KMS/Vault, object storage (optional)
```

- 控制面和数据面可以共用一个镜像，以 `--role=control|gateway` 启动。
- 本地 Agent 永远不部署在 Hub 集群，也不由 Hub 反向拨号。
- 设备连接默认是 Agent 主动出站 HTTPS；不需要 NAT 穿透或边缘隧道。
- SaaS 后置；企业版再做专属实例、区域和数据驻留。

## 5. Hub 控制面

### 5.1 模块

| 模块 | 职责 |
| --- | --- |
| Identity | OIDC、邮箱邀请、会话、MFA 对接、SCIM |
| Tenant | 租户、成员、角色、邀请、租户切换 |
| Device Registry | 配对、设备公钥、心跳、版本、吊销 |
| Config | 供应商、模型、路由、AgentProfile、版本发布 |
| Credentials | 供应商密钥加密、轮换、指纹、作用域 |
| Catalog | 模型、别名、能力、上下文、价格 |
| Usage | 中心请求账本、本机元数据接入、聚合、导出 |
| Quota | 租户/成员/密钥/模型级预算、RPM/TPM、并发 |
| Audit | 管理动作、配对、密钥、配置、支持访问 |
| Billing | 席位、许可、发票；MVP 可后置 |

### 5.2 身份与租户

- 身份优先复用现有 IdP；生产用 OIDC，小团队可用邮箱 magic link。
- 自托管可用 Keycloak、Authentik、Entra、Google Workspace 等任意 OIDC IdP。
- 一个 User 可属于多个 Tenant；Membership 决定角色，不把角色写在 User 上。
- 登录先解析 `(issuer, subject)` 到 `user_identities`，再按 Membership 选租户；
  相同邮箱只有在 IdP 标记已验证且用户确认后才合并，不凭邮箱自动合并。
- Owner/Admin/Member/Billing/Viewer 是最小角色集；后续再做 `resource.action`
  自定义权限。
- 所有控制面写操作校验 `tenant_id + user_id + role`；角色变化写审计。
- **Solo 没有登录/注册。** 本地模式不需要 Hub 账号，也不生成云端用户；安装即用。
- **Team/Enterprise 需要身份，但不需要自建密码。** 不实现自有密码注册、找回和
  MFA；OIDC 是主路径，magic link 只做小团队兜底。
- **设备认证独立于用户登录。** 用户登录用于控制台；设备用密钥对换短期令牌。
  不能用控制台 session 调模型，也不能用设备令牌管理租户。

### 5.3 设备与配对

1. `agent pair` 生成 Ed25519 密钥对，私钥进 OS 钥匙串。
2. Agent 调用 `/agent/v1/pair/start`，拿到一次性 code 和浏览器 URL；无浏览器、

   SSH 或远程开发机打印 URL 和 code，允许在另一台设备完成确认。
3. 用户在浏览器登录 Hub，确认设备名称、系统和租户。
4. Agent 轮询配对状态，拿到短期设备令牌和租户信息。
5. Agent 用设备私钥签名换短期数据面令牌；长期 bearer key 不落 Agent 配置。

设备吊销后，Hub 立即拒绝该设备的令牌；数据面校验设备版本或吊销列表，不能只等令牌
自然过期。

配对端点和状态查询必须限速；配对码只存 hash，短有效期，使用后失效。

MVP 一台设备只绑定一个租户。同一用户可以在 Web 控制台切换多个租户，但本机
Agent 要切换租户需重新配对或使用另一台设备；后续若支持一设备多租户，增加
`device_tenant_bindings`，不要给 `devices` 加多个租户列。

没有 Hub 的 Solo 模式跳过第 1–5 步：本地生成本机身份和 loopback token，profile
由本机生成，不产生中心设备记录。

### 5.4 配置与发布

- 配置对象：Provider、Model、Route、AgentProfile、Policy。
- 每次变更生成 revision；发布时生成签名 snapshot。
- snapshot 只带凭据引用/密文，不带明文供应商密钥。
- 数据面只读 snapshot，按 `tenant_id + revision` 缓存。
- 发布支持 canary、回滚和审计；MVP 可以先只做全量发布。
- AgentProfile 只包含期望状态，不包含本机路径、文件内容或命令行。

### 5.5 密钥

- 每个租户一个 DEK；KMS/Vault 管理 KEK。
- 供应商密钥信封加密后落库；明文只在请求路径内存中出现。
- 读取 API 只返回掩码、指纹、最后使用时间；没有“取回明文”接口。
- 轮换和吊销写审计；旧密钥保留到确认无请求使用。
- 自托管 MVP 支持 KMS/Vault；本地开发使用开发专用密钥，不用于生产。

### 5.6 用量、配额和审计

- 中心请求由数据面直接记 UsageEvent；本机订阅由 Agent 上报元数据。
- 每日聚合 `usage_daily`，明细保留期可配置。
- 预算/配额按租户、成员、密钥、模型和设备作用域。
- 审计事件不可由租户删除；支持导出和保留期。
- 支持访问（平台管理员临时进入租户）必须显式授权、限时、全量审计。

### 5.7 计费

MVP 可以只做席位记录和手工开票；不要一开始就做完整计费系统。SaaS 后用 Stripe/
Paddle 等；自托管用签名许可证。BYOK 不收用量加价，托管密钥的加价另算。

## 6. Hub 数据面

### 6.1 请求路径

1. 解析 API Key 或设备短期令牌，得到 `tenant_id`、成员、设备、作用域。
2. 按模型别名找到 Route 和目标 Provider。
3. 校验模型访问、预算、RPM/TPM、并发和供应商健康。
4. 选择目标，执行协议适配和请求转发。
5. 流式转发；处理取消、超时和上游错误。
6. 结束后写 UsageEvent；请求成功不依赖用量写入完成。
7. 记录访问日志和指标，不记录 Authorization、密钥或 body。

### 6.2 认证与作用域

- 数据面支持设备短期令牌和租户 ClientKey；不允许所有设备共享一个租户 bearer key。
- 令牌带 `tenant_id`、`device_id`/`user_id`、模型范围、预算范围和过期时间。
- 数据面不接受控制面 session；控制面 session 不能调用模型。
- 设备令牌只能同步、上报和调用模型；不能创建租户、读取其他设备或修改计费。

### 6.3 路由与回退

- 模型别名是团队接口，不直接把供应商模型名暴露给 Agent。
- 路由策略 MVP 只做优先级、权重、回退和健康检查。
- 供应商失败时，仅在“尚未向客户端发送首字节”前重试；已经开始流式输出后不重试。
- 每个 Provider/Key 有熔断器和并发上限；失败要有明确错误码。
- 不在路由里执行用户脚本；不允许任意 URL 或任意命令。

### 6.4 协议适配

原生端点优先：

| 端点 | 输入协议 | 默认目标 | 说明 |
| --- | --- | --- | --- |
| `/v1/chat/completions` | OpenAI Chat | OpenAI-compatible | 不支持的能力明确拒绝 |
| `/v1/responses` | OpenAI Responses | Responses-capable | 保留工具调用和 reasoning 字段 |
| `/v1/messages` | Anthropic Messages | Anthropic-compatible | Claude Code 的主路径 |
| `/v1/messages/count_tokens` | Anthropic Messages | 本地估算或供应商 | Claude Code 依赖；不记用量 |
| `/v1/models` | OpenAI/Anthropic catalog | 各提供商 | 只列出租户可见模型 |

对外模型 id 约定：Hub 模型为 `central/<alias>`，本机订阅为 `local/<id>`。
`/v1/models` 只返回当前 Agent 能用的子集；未加前缀的模型 id 按本机 profile 的
默认别名解析，不能用模型名猜租户。

`count_tokens` 返回 Anthropic 兼容的 `{"input_tokens": N}`；不能调用供应商计数
时用本地估算，不记用量。Claude Code 的 `[1m]` 等模型后缀在路由前解析，不原样
传给上游。

跨协议转换只在能力矩阵允许时进行，例如把 Anthropic Messages 转成 OpenAI Chat 的
文本/工具子集。不能保证语义时返回 `unsupported_conversion`，不要静默丢字段。
Gemini 的 `generateContent` 端点 Phase 2 加入；MVP 先做 Claude Code/Codex 主路径。

### 6.5 流式、超时和取消

- 统一使用 SSE；保持上游事件顺序，翻译后的流式事件不聚合后再发。
- 客户端断开始终取消上游请求，避免继续计费。
- 连接超时、首 token 超时、总超时可配置；不同供应商有不同默认值。
- 首 token 前可重试一次；首 token 后不重试。
- 上游 429/5xx 返回可重试错误；不要把错误合并成一个 `upstream_error`。

### 6.6 配额和预算

- RPM/TPM 使用令牌桶；多副本共享 Redis，单副本可用内存实现。
- 预算分软限制（告警）和硬限制（拒绝）；硬限制在数据面执行。
- Redis 不可用时，硬限制默认 fail closed，软告警 fail open；具体策略按租户配置。
- 本机订阅的配额无法由 Hub 强制，只能由 Agent 尽力执行并标注 `self_reported`。

### 6.7 用量与价格

UsageEvent 至少包含：

- `tenant_id`、`user_id`、`device_id`、`client_key_id`、`source`、`trust`
- `provider_id`、`model_alias`、`upstream_model`、`request_id`、`idempotency_key`
- input/output/cache/reasoning tokens、cost、latency、status、error_code
- `started_at`、`finished_at`

中心请求写 `source=hub, trust=verified`；本机订阅写 `source=local, trust=self_reported`。用量写入用本地 spool/outbox 异步落库；请求成功不依赖用量插入，
但必须有 lag 告警和对账任务。

### 6.8 可观测性

- OpenTelemetry trace：请求、路由、供应商调用、用量写入；不记录 prompt/reply。
- 指标：请求量、错误率、p50/p95/p99、token、成本、配额拒绝、供应商健康。
- 结构化日志：request_id、tenant_id、route、provider、status；不含密钥和 body。
- 审计与运行日志分开存储、分开保留期。

### 6.9 出站与 SSRF

- Provider base URL 只允许 http/https；解析失败、空值不拨号。
- 默认拒绝回环、私网、link-local、metadata 地址和跨源重定向。
- 域名在拨号时重新解析并校验 IP，防 DNS 重绑定；不能只检查字面 IP。
- 自托管允许访问内网模型时，用租户/部署级 allowlist 显式放开并审计。
- 代理、余额查询、价格目录下载也走同一套出站策略。

## 7. 本地 Agent

### 7.1 组件

| 模块 | 职责 |
| --- | --- |
| CLI / Tray | 配对、状态、连接/断开、回滚、更新 |
| Device Identity | Ed25519 密钥对、OS 钥匙串、签名、轮换、吊销 |
| Discovery | 发现 Claude Code、Codex、Gemini CLI、OpenCode 等 |
| Config Adapters | 检测、读取、plan、apply、verify、rollback、drift |
| Local Edge | 127.0.0.1 统一入口；协议端点、模型目录、路由 |
| Local Credentials | 读取本机订阅；默认不上传；只读优先 |
| Sync Client | 拉取 profile/catalog/policy；上报状态和用量元数据 |
| Updater | 签名更新、分阶段发布、失败回退 |
| Diagnostics | 本地日志、脱敏诊断包、doctor 检查 |

### 7.2 生命周期

```text
install -> [pair] -> run background service -> discover agents
        -> connect/disconnect -> apply/rollback -> update -> uninstall
```

- 方括号步骤仅 Team/Enterprise；Solo 安装后直接进入后台服务和发现流程。
- 安装器注册用户级后台服务；登录后自启，单实例锁。
- 后台服务按平台注册：Windows 用户级服务/任务、macOS LaunchAgent、Linux
  `systemd --user`；无 systemd 时退化为前台运行。
- Local Edge 默认固定 loopback 端口；端口冲突时改端口并重写 Agent 配置。
- 前台 CLI 负责 diff、确认和回滚；后台服务只做代理、同步和心跳。
- `agent pair` 默认打开浏览器；无浏览器、SSH/远程开发机打印 URL 和 code，允许
  在另一台设备完成确认。
- 卸载时提示是否恢复所有接入前的 Agent 配置。

### 7.3 Agent 发现与适配

目标 Agent 支持矩阵（MVP 只验收 Claude Code/Codex）：

| Agent | 启动支持 | 配置 | 协议 |
| --- | --- | --- | --- |
| Claude Code | 是 | `settings.json` | Anthropic Messages |
| Codex | 是 | `config.toml` + catalog | OpenAI Responses |
| Gemini CLI | Phase 2 | `.env` + settings | Gemini |
| OpenCode | Phase 2 | `opencode.json` | OpenAI-compatible |
| Cursor/Aider/WorkBuddy | 后续 | 各自格式 | 按能力接入 |

适配器接口：

```text
Detect() -> InstallState
Inspect() -> CurrentConfig
Plan(profile) -> ChangeSet
Apply(ChangeSet) -> AppliedState
Verify(AppliedState) -> Status
Rollback(ChangeSet) -> RestoredState
```

适配器只改已知字段，保留未知字段和用户注释。Agent 版本升级后字段变化时，适配器要
版本化，失败不写，并显示具体原因。

不同 Agent 对 base URL 是否包含 `/v1` 的约定不同；适配器按 Agent 和版本写入并
验证，不能用一个字符串套所有 Agent。

### 7.4 配置写入、漂移与回滚

- 写入前备份原文件，记录 hash、时间、Agent 版本和变更字段。
- 原子写：临时文件、fsync、rename；写前加文件锁，避免和 Agent 同时写。
- 每次 apply 展示 diff，用户确认后才写。
- 记录“接入前值”，断开时只恢复仍等于 Agent 写入值的字段；用户手改过的字段不回滚。
- 定期检测 drift；发现 drift 只提示，不静默覆盖。
- Hub 下发的 profile 不包含路径、文件内容或命令；路径由本机适配器决定。

### 7.5 Local Edge

- 只监听 `127.0.0.1`；需要局域网访问时显式开启并加认证。
- 每个安装生成一个本机随机 token，写入 Agent 配置；用于防止同机其他程序误用，
  不宣称能防同用户恶意软件。
- 暴露协议端点：`/v1/messages`、`/v1/messages/count_tokens`、`/v1/responses`、
  `/v1/chat/completions`、`/v1/models`；Gemini 端点后置。
- 模型目录合并：Hub 模型统一暴露为 `central/<alias>`；租户启用本机订阅时，
  再追加 `local/<id>`；命名空间隔离，中心模型不覆盖同名 local 模型。
- 收到 Agent 的 LocalEdgeToken 后先校验，再换成设备短期令牌转发 Hub；绝不把
  LocalEdgeToken 发给 Hub，也不把 Hub 设备令牌写进 Agent 配置。
- WSL/容器/远程开发：Local Edge 与编码 Agent 必须在同一 loopback 命名空间；
  跨 WSL/容器用显式端口转发和认证，不假设 `127.0.0.1` 共享。
- 按 Agent 能力过滤目录，不把 OpenAI 模型塞给只支持 Anthropic 的 Agent。
- 上游不可达时返回明确错误；本机订阅继续工作，中心模型显示离线。

### 7.6 本机订阅

本机订阅是差异化能力，也是合规风险最高的部分。它不进入 Team MVP 的验收范围；
Phase 2 以 feature flag 首次交付。

- 每个设备只使用自己已登录的订阅；不把凭据上传 Hub，不做账号池化/共享。
- 默认只读凭据；需要运行本机 CLI 时，只在 Agent 进程内启动，不执行 Hub 下发的命令。
- Team 默认关闭；Solo 可直接使用；租户策略显式启用后才出现 `local/*` 目录。
- 首版本机订阅只支持 Claude Code；Codex/Gemini 按供应商行为和条款逐项评估。
- 租户策略可以完全禁用本机订阅；合规客户使用“仅中心模型”。
- 产品文案不能暗示“共享订阅”“无限额度”或“绕过供应商计费”。
- 上线前做供应商条款、账号风险和法律评审；不能把本机订阅作为唯一商业模式。

### 7.7 同步协议

Hub 下发的 profile 是声明式 JSON，例如：

```json
{
  "profileId": "ap_123",
  "deviceId": "dev_123",
  "agentId": "codex",
  "mode": "local_edge",
  "localEdgePortHint": 4319,
  "catalogRevision": "cat_42",
  "policyRevision": "pol_7",
  "clientKeyRef": null,
  "allowedLocalModels": false,
  "revision": 12
}
```

- 示例是 Team 默认关闭本机订阅；租户启用后，`allowedLocalModels` 才为 true。
- `localEdgePortHint` 只是默认提示；实际端口由本机决定，并在应用结果中回报，
  Hub 不把端口当作租户策略。
- `allowedLocalModels` 为 true 只表示租户策略允许，不代表凭据可上传；Agent 仍需
  本机登录，且本机订阅未启用时目录不出现 `local/*`。
- `clientKeyRef` 是服务端引用，不是密钥；本地助手模式用设备令牌，该引用只留给
  受管直连模式。
- 同步用 ETag/revision 轮询或 SSE；MVP 轮询即可。
- 应用结果只上报 `applied`、`drift`、`failed`、`unsupported` 和本地诊断码；
  不回传文件内容、路径或凭据。
- 拉不到新 profile 时继续使用最后一次成功配置，并显示“配置过期”。

### 7.8 更新与供应链

- 发布物签名（Ed25519/minisign），Agent 验证签名后才安装。
- 分阶段发布：内部 → canary → 全量；失败自动回退。
- 生成 SBOM，依赖锁定；安装器和自动更新走 HTTPS。
- Agent 版本与 Hub API 版本有最低兼容矩阵；旧版本只读/提示升级。

### 7.9 本地安全

- 代码签名、签名更新、安装包校验。
- 只改已知 Agent 的已知字段；不执行 Hub 下发的任意命令。
- 本地代理不能成为 SSRF 跳板；供应商地址按本机策略校验。
- 诊断包脱敏：不含 prompt、token、cookie、密钥和完整配置文件。
- 本机日志默认保留 7 天，可配置；不写请求 body。

## 8. 数据模型

### 8.1 核心表

| 表 | 作用 | 关键字段 |
| --- | --- | --- |
| `tenants` | 工作区 | `id`, `name`, `slug`, `plan`, `region`, `status` |
| `users` | 全局身份 | `id`, `email`, `display_name`, `status`, `created_at` |
| `user_identities` | 外部 IdP 身份 | `id`, `user_id`, `issuer`, `subject`, `email_at_idp`, `verified_at` |
| `idp_connections` | 租户/企业 OIDC 配置 | `id`, `tenant_id`, `issuer`, `client_id`, `secret_ref`, `status` |
| `memberships` | 租户成员 | `tenant_id`, `user_id`, `role`, `status` |
| `invitations` | 邀请 | `tenant_id`, `email`, `role`, `token_hash`, `expires_at` |
| `devices` | 设备 | `id`, `tenant_id`, `user_id`, `public_key`, `os`, `arch`, `version`, `last_seen_at` |
| `pairing_codes` | 配对码 | `id`, `tenant_id`, `user_id`, `code_hash`, `expires_at`, `used_at` |
| `agent_profiles` | Agent 期望状态 | `id`, `tenant_id`, `device_id`, `agent_id`, `desired_state`, `revision`, `status` |
| `providers` | 供应商 | `id`, `tenant_id`, `type`, `name`, `base_url`, `config`, `status` |
| `provider_credentials` | 供应商密钥 | `id`, `tenant_id`, `provider_id`, `encrypted_dek`, `ciphertext`, `fingerprint`, `status` |
| `models` | 租户模型别名 | `id`, `tenant_id`, `alias`, `provider_id`, `upstream_model`, `capabilities`, `status` |
| `price_catalog` | 全局价格目录 | `provider`, `model`, `input_price`, `output_price`, `cache_price`, `currency`, `effective_from` |
| `routes` | 路由 | `id`, `tenant_id`, `alias`, `strategy`, `config`, `revision` |
| `route_targets` | 路由目标 | `id`, `tenant_id`, `route_id`, `model_id`, `weight`, `priority` |
| `client_keys` | 调用密钥 | `id`, `tenant_id`, `name`, `key_hash`, `scopes`, `limits`, `expires_at`, `revoked_at` |
| `usage_events` | 用量明细 | `id`, `tenant_id`, `source`, `trust`, `device_id`, `client_key_id`, `request_id`, `idempotency_key`, `provider_id`, `model`, `tokens`, `cost`, `latency_ms`, `status`, `created_at` |
| `usage_daily` | 聚合 | `tenant_id`, `day`, `dimension`, `calls`, `tokens`, `cost` |
| `budgets` | 预算 | `id`, `tenant_id`, `scope_type`, `scope_id`, `period`, `limit_usd`, `action` |
| `quotas` | 限额 | `id`, `tenant_id`, `scope_type`, `scope_id`, `window`, `limit`, `unit` |
| `audit_events` | 审计 | `id`, `tenant_id`, `actor_type`, `actor_id`, `action`, `target`, `result`, `ip`, `created_at` |

MVP 的 `devices` 行带 `tenant_id`，一台设备只属于一个租户。若后续支持一设备多租户，
新增 `device_tenant_bindings`，不要把 `tenant_id` 改成数组或逗号分隔字符串。

### 8.2 租户隔离

- `users`、`user_identities` 和 `price_catalog` 是全局表；其余租户拥有的表都带
  `tenant_id`。
- 用户身份表只由 auth 服务读写；租户控制台只读 `memberships` 视图，不能查询
  `user_identities`。
- Repository 不提供无租户的 `FindByID`；查询必须带租户上下文。
- PostgreSQL RLS 作为第二道防线；每个事务设置 `SET LOCAL app.tenant_id`，连接归还
  连接池前清理。
- 唯一索引带租户维度，例如 `(tenant_id, provider_name)`。
- 缓存键、队列键、锁、限流键、对象存储前缀都带 `tenant_id`。
- 跨租户测试是发布门禁：A 的密钥、模型、用量、设备、审计不能被 B 读取。

### 8.3 版本与幂等

- 配置对象有 `revision`；发布记录保留旧版本和操作者。
- 控制面写操作带 `Idempotency-Key`；重复提交返回同一结果。
- 用量事件带 `idempotency_key`；Agent 重试不重复计费。
- Provider 请求带 `request_id`；日志、用量和供应商错误可关联。

## 9. API 设计

### 9.1 数据面

| 方法 | 路径 | 认证 | 说明 |
| --- | --- | --- | --- |
| POST | `/v1/chat/completions` | ClientKey/设备令牌 | OpenAI Chat |
| POST | `/v1/responses` | ClientKey/设备令牌 | OpenAI Responses |
| POST | `/v1/messages` | ClientKey/设备令牌 | Anthropic Messages |
| POST | `/v1/messages/count_tokens` | ClientKey/设备令牌 | Claude Code 计数；不记用量 |
| GET | `/v1/models` | ClientKey/设备令牌 | 租户可见模型 |
| GET | `/healthz` | 无 | 仅存活，不暴露租户信息 |

Gemini 的 `generateContent` 端点在 Phase 2 加入；上表只列 MVP 端点。

### 9.2 控制面

```text
/api/v1/auth/*               OIDC 回调、会话
/api/v1/tenants              租户
/api/v1/tenants/{id}/members
/api/v1/providers
/api/v1/models
/api/v1/routes
/api/v1/client-keys
/api/v1/devices
/api/v1/agent-profiles
/api/v1/usage
/api/v1/budgets
/api/v1/audit
/api/v1/support-grants      平台管理员限时支持访问
/api/v1/settings
```

控制面用用户会话/OIDC；每个请求校验租户成员和角色。管理 API 不暴露在数据面端口。

### 9.3 设备面

| 方法 | 路径 | 认证 | 说明 |
| --- | --- | --- | --- |
| POST | `/agent/v1/pair/start` | 设备公钥 | 创建配对码 |
| GET | `/agent/v1/pair/status` | 配对码 | 查询批准状态 |
| POST | `/agent/v1/token` | 设备签名 | 换短期数据面令牌 |
| GET | `/agent/v1/sync` | 设备令牌 | 拉 profile/catalog/policy |
| POST | `/agent/v1/heartbeat` | 设备令牌 | 版本、状态、最后在线 |
| POST | `/agent/v1/usage` | 设备令牌 | 本机用量元数据，幂等批量 |
| POST | `/agent/v1/events` | 设备令牌 | apply/drift/error 事件 |

设备 API 不出现 `path`、`home`、`file` 字段。配置路径由 Agent 按本机环境决定。

### 9.4 错误模型

```json
{
  "error": {
    "code": "quota_exceeded",
    "message": "Monthly budget exhausted",
    "request_id": "req_123",
    "retryable": false,
    "details": {"scope": "tenant", "resets_at": "2026-12-01T00:00:00Z"}
  }
}
```

- 错误码稳定、可分类：`auth_failure`、`model_not_found`、`quota_exceeded`、
  `rate_limited`、`unsupported_conversion`、`provider_unavailable`、`config_drift`。
- 不返回供应商密钥、内部 SQL、堆栈或跨租户信息。
- 流式请求开始后出错，使用 SSE error event，不再返回 HTTP 错误码。

### 9.5 版本化

- `/v1`、`/api/v1`、`/agent/v1` 独立版本。
- 只做向后兼容的增量；破坏性变更升 v2。
- Agent 与 Hub 有最低版本矩阵；Hub 可以拒绝过旧 Agent 的控制面写操作。

## 10. 安全与隐私

### 10.1 威胁模型

| 威胁 | 影响 | 设计响应 |
| --- | --- | --- |
| 租户 A 读租户 B 数据 | 数据泄露 | RLS、repository 租户上下文、跨租户测试 |
| ClientKey 被盗 | 盗用模型额度 | 短有效期、模型/预算范围、设备绑定、可吊销 |
| 设备被入侵 | 本机订阅泄露 | 私钥进 OS 钥匙串、短期令牌、设备吊销 |
| 中心被 SSRF | 访问内网/metadata | 出站 allowlist、DNS 重新解析、拒绝私网/回环 |
| 本机代理被滥用 | 本机文件/网络风险 | 只监听 loopback、本机 token、已知适配器 |
| 供应链攻击 | 植入后门 | 签名发布、SBOM、依赖锁定、可回滚 |
| Prompt 注入 | Agent 执行错误操作 | 网关不解决；标注内容信任边界，后续加 guardrails |

### 10.2 凭据分层

| 层 | 持有者 | 用途 | 约束 |
| --- | --- | --- | --- |
| ProviderCredential | Hub KMS | 调供应商 | 按租户加密，只写不读回 |
| DeviceCredential | Agent / OS 钥匙串 | 证明设备身份 | 绑定租户/设备，短期令牌，可吊销 |
| LocalEdgeToken | Agent 配置 | 访问本机 loopback | 只在本机有效，不是中心凭据 |
| ClientKey | 设备/用户 | 调 Hub 数据面 | 按设备/用户签发，带范围，可吊销 |

Agent 配置默认只出现 LocalEdgeToken 和 loopback 地址，不出现 ProviderCredential
或中心长期 ClientKey。企业“Agent 直连中心”是受管设备例外，需要 MDM 写入和轮换，
不作为普通用户路径。

### 10.3 租户隔离

- 数据库：`tenant_id` + RLS + 组合外键/唯一索引。
- 缓存：所有键带 `tenant_id`；不缓存跨租户的模型目录或配额。
- 对象存储：按租户前缀；导出文件签名 URL 短期有效。
- 日志/指标：带租户 id，但不把租户 A 的内容写进 B 的查询结果。
- 异步任务：队列消息带 `tenant_id`，worker 重新校验租户上下文。
- 测试：A/B 双租户 fixture；所有资源类型都有跨租户读取测试。

### 10.4 Hub 出站

- 禁止 metadata、link-local、回环和私网目标；自托管内网模型用显式 allowlist。
- DNS 解析在拨号时进行，并校验解析后的 IP；防 DNS 重绑定。
- 不跟随跨源重定向；代理/余额/价格查询同样受控。
- 供应商错误和响应不能携带内部网络信息到客户端。

### 10.5 本地安全

- Local Edge 只监听 loopback；局域网模式必须显式开启并加认证。
- 只改已知 Agent 的已知字段；不执行 Hub 下发的命令。
- 写入前备份、原子写、写后校验；失败不覆盖原文件。
- 诊断包脱敏，不含 prompt、token、cookie、密钥和完整配置。
- 同用户恶意软件不在防护范围内；产品文案不能把 loopback token 说成强隔离。

### 10.6 供应链

- Hub/Agent 发布物签名；安装器校验签名和 hash。
- SBOM、依赖锁定、漏洞扫描；关键依赖做来源和许可证审查。
- 数据库迁移可回滚；生产升级先跑 canary。
- 第三方模型 SDK 不直接信任；所有 provider 响应按不可信输入处理。

### 10.7 数据保留与合规

- 默认只保存用量元数据、设备状态和审计事件，不保存 prompt/reply。
- 内容审计是租户级显式开关，单独加密、单独保留期、单独权限。
- 本机订阅内容默认不进入 Hub；边缘隧道（如果以后做）必须在合同中明确。
- 支持按租户导出/删除；支持数据驻留和企业 DPA。
- 订阅账号复用涉及供应商条款；上线前做法务和安全评审。

## 11. 可靠性与性能

### 11.1 初始目标

以下是一期工程目标，不是对外 SLA。MVP 先单副本部署，先保证可恢复和可观测；
99.9% 与多副本是 Phase 3 目标。

- MVP 记录控制面和数据面的实际可用性，不对外承诺 99.9%。
- Phase 3 多副本后，控制面和数据面月可用性目标 99.9%。
- 非流式请求 p95 网关额外延迟不超过 50ms（不含供应商和网络）。
- 流式首 token 网关额外延迟 p95 不超过 100ms。
- 用量入库 p95 lag 小于 60 秒；对账任务发现缺口并告警。

### 11.2 请求处理

- 连接池按 Provider/租户隔离；慢供应商不能占满全局连接。
- 每请求有 deadline；客户端取消向上游传播。
- 首 token 前可重试一次；首 token 后不重试，避免重复计费和重复输出。
- 上游 429/5xx 返回 retryable；4xx 不重试。
- 流式响应使用背压；慢客户端不能无限占用内存。

### 11.3 配额一致性

- Redis 做多副本令牌桶；Postgres 是预算和账本的事实源。
- 硬限制在数据面拒绝；软限制只告警。
- 定期从 usage_events 重算预算；发现 Redis/Postgres 偏差时告警。
- Redis 故障时按租户策略 fail closed 或 fail open；默认硬限制 fail closed。

### 11.4 故障降级

| 故障 | 行为 |
| --- | --- |
| Hub 不可达 | 本机订阅继续；`central/*` 返回明确错误 |
| Postgres 不可用 | 数据面用最后快照短时服务；用量 spool；恢复后补写 |
| Redis 不可用 | 限流降级；硬预算按策略 fail closed |
| 单个 Provider 不可用 | 路由回退/熔断；其他 Provider 继续 |
| Agent 崩溃 | 后台服务自动重启；Agent 配置仍指向本机入口 |
| profile 拉取失败 | 使用最后成功配置，显示“配置过期” |

### 11.5 容量

- 数据面无状态，水平扩容；Postgres 连接数按副本限制。
- 大租户的模型目录和配置 snapshot 分版本缓存，避免每请求查库。
- 用量写入批量化；每日聚合异步生成。
- 对象存储用于审计导出和长期用量归档，不进入请求热路径。

## 12. 技术选型

以下是建议默认，不是不可变约束：

| 层 | 建议 | 理由 |
| --- | --- | --- |
| Hub / Agent | Go（当前稳定版） | 单二进制、跨平台、并发和 HTTP 生态成熟 |
| HTTP | 标准库 `net/http` + 轻量路由 | 减少框架锁定；流式转发可控 |
| 数据库 | PostgreSQL 16+ | RLS、JSONB、成熟运维 |
| SQL | `pgx` + `sqlc` + `goose`/`atlas` | 显式 SQL，方便 RLS 和审计 |
| 缓存/限流 | Redis 7+（可选） | 多副本令牌桶、短期缓存 |
| 身份 | 通用 OIDC + 邮箱 magic link | 不自建密码体系 |
| 密钥 | 云 KMS / Vault Transit | 信封加密，支持轮换 |
| Web | React + TypeScript + Vite | 管理台迭代快 |
| 可观测性 | OpenTelemetry + Prometheus + Grafana | 请求、路由、用量可追踪 |
| 打包 | GoReleaser + MSI/pkg/deb/rpm + Homebrew/Scoop | 覆盖 Windows/macOS/Linux |
| 桌面 | Tauri（后置） | 复用 Web，不阻塞 CLI |

**模块化单体优先。** Hub 控制面和数据面可以先在一个 Go module 里，用两个进程角色
部署；不要一开始拆成十几个服务。等数据面确实成为独立扩容/故障域，再拆。

## 13. 仓库与模块边界

默认新建独立仓库，不在当前 AIGate 仓库内追加模块；若组织要求单仓，只能作为无共享
依赖的顶层目录，并保留独立发布、数据库和部署。

```text
cmd/hub              control 或 gateway 角色入口
cmd/agent            CLI + 后台服务入口
internal/hub/        auth/tenant/device/config/catalog/usage/quota/audit
internal/gateway/    protocol/router/provider/usage
internal/agent/      discovery/adapters/edge/sync/keychain/updater
internal/platform/   postgres/redis/kms/otel
pkg/protocol/        共享协议类型和转换能力矩阵
web/                 Hub 管理台
deploy/compose/      Docker Compose
deploy/helm/         后续
docs/                运行、开发和 API 文档
```

依赖规则：

- `cmd/hub` 不得引用 `internal/agent`。
- `internal/gateway` 不读本机 home、不读 JSON 配置文件；只接收租户快照。
- `internal/agent` 不直接访问 Postgres/Redis；只通过 Hub API。
- `pkg/protocol` 不依赖具体供应商 SDK；适配器在 gateway/provider 层。
- 共享代码只能放 `pkg/` 或 `internal/platform/`，不能把本机能力放进公共库。

CI 必须包含：

- `go test ./...`、`go test -race ./...`、`golangci-lint`。
- Postgres 集成测试和跨租户测试。
- Agent 适配器的 golden file 测试；至少覆盖 Windows/macOS/Linux 路径。
- Web build、类型检查和 API schema 校验。
- 依赖/许可证扫描、SBOM、发布物签名。

## 14. MVP 与实施阶段

### 14.1 MVP 范围

**Hub：**

- 一个区域；一个用户可属于多个租户，但 UI 先简单。
- OIDC + 邮箱 magic link；Owner/Admin/Member。
- OpenAI、Anthropic、任意 OpenAI-compatible 供应商。
- 数据面端点：Anthropic Messages（含 count_tokens）、OpenAI Chat、OpenAI
  Responses；Gemini 后置。
- 模型别名、优先级/权重/回退、基础预算和 RPM/TPM。
- 设备配对、吊销、AgentProfile、用量、基础审计。

**Agent：**

- Windows/macOS/Linux；CLI + 用户级后台服务。
- Claude Code、Codex 适配器；Gemini/OpenCode Phase 2。
- 本机 loopback 入口、中心模型目录、配置 apply/rollback/drift。
- 本机订阅不在 MVP 验收范围；Phase 2 以 Claude Code feature flag 首次交付，
  不做账号池化。

**明确不做：**

- SSO/SCIM、复杂计费、HA、Helm、边缘隧道、MCP 网关、插件市场、聊天 UI、
  语义缓存、公开 API 转售、共享订阅。

### 14.2 阶段

#### Phase 0：Walking Skeleton

- 新仓库、数据库 schema、租户/成员最小模型。
- 一个 Hub 数据面 + 一个 Anthropic-compatible Provider + Anthropic Messages
  与 count_tokens 端点（Claude Code 主路径）。
- 一个 Agent CLI + 一个 Agent 适配器（Claude Code）。
- 设备配对、bootstrap 管理员、手动 ClientKey、最小用量记录。
- 验收：新机器安装 Agent → 配对 → 连接 Claude Code → 请求经 Hub 成功 → 用量可见。

#### Phase 1：Team MVP

- 成员邀请、角色、设备列表、吊销。
- Codex 适配器；补齐 OpenAI Chat + OpenAI Responses。
- 模型别名/路由/回退；基础预算和限流。
- 用量页面、审计基础、Agent 配置回滚。
- 验收：两个租户、两个设备、两种 Agent 端到端可用；跨租户测试通过。

#### Phase 2：差异化

- 本机订阅（Claude Code）和 `central/*` / `local/*` 模型目录合并。
- Gemini/OpenCode 适配器；离线队列和配置过期提示。
- 用量导出、预算告警、更多 Provider。
- 托盘/桌面壳可选。
- 验收：本机凭据不出设备；Hub 宕机时本机模型可用；重复上报不重复计费。

#### Phase 3：企业

- SSO/SCIM、MFA 强制、审计导出、数据驻留。
- HA、Helm、专属实例、KMS/HSM 集成。
- 计费/许可、支持访问、SLA。

### 14.3 每个阶段的完成定义

- 有可复现的端到端测试，不只测单个包。
- 有跨租户/权限测试；失败时阻止发布。
- 有回滚路径；配置和数据库迁移都能回退。
- 文档更新到用户能按步骤完成安装、配对和接入。
- 明确“跑了什么、没跑什么”；不把未验证的平台写成支持。

## 15. 开放决策

| 决策 | 建议默认 | 说明 |
| --- | --- | --- |
| 产品名/品牌 | 待定 | 不使用当前 AIGate 名称以免混淆两个产品 |
| Hub/Agent 语言 | Go | 单二进制、跨平台；若改 Rust 需在 Phase 0 重新评估 |
| 开源许可证 | Apache-2.0 核心 + 企业功能另许可 | 需法务确认；不能复制 AGPL 代码 |
| 首发 Agent | Claude Code + Codex | 覆盖最大编码 Agent 需求 |
| 首发协议 | Anthropic Messages + OpenAI Responses/Chat | Gemini 后置 |
| 一台设备多租户 | MVP 否；一设备一租户 | 影响设备令牌、模型命名和 profile；后续用 `device_tenant_bindings` |
| 本机订阅 | Team 默认关闭，Solo 可用；首发 Claude Code | 供应商条款和法律风险 |
| 身份 | OIDC + magic link | 不自建密码 |
| 部署 | 自托管 Compose 优先 | SaaS 后置 |
| 计费 | 席位 + BYOK | 暂不做用量加价 |
| Agent 直连中心 | 仅受管设备例外 | 普通用户不走 |
| 边缘隧道 | 一期不做 | 复杂度和信任成本高 |
| 内容日志 | 默认关闭 | 元数据优先 |
| 数据驻留 | 企业版 | SaaS 前明确 |
| 桌面应用 | CLI 稳定后再做 | 不阻塞核心价值 |

## 16. 风险

- **供应商条款**：本机订阅、账号复用和自动调用可能违反条款；不能把共享订阅做成卖点。
- **协议漂移**：Claude Code/Codex 的配置和协议会变；适配器必须版本化、可回滚。
- **配置写入风险**：写错 Agent 配置会让用户无法工作；必须 diff、备份、原子写、回滚。
- **本地代理单点**：Agent 崩溃会让所有 Agent 不可用；需要服务守护、健康检查和回滚。
- **租户隔离**：缓存、导出、异步任务和日志最容易漏租户；跨租户测试必须是门禁。
- **用量准确性**：流式取消、重试和本机上报都会造成对账差异；需要幂等和对账任务。
- **供应链**：Agent 有本机权限，更新通道是高价值攻击面；必须签名和分阶段发布。
- **范围膨胀**：不要同时做聊天 UI、模型市场、复杂计费、插件市场和边缘隧道。
- **商业模型**：开源核心 + 企业功能需要清晰边界；不能把关键安全能力放在付费墙后。

## 17. 参考资料

- [中心网关 + 本地助手改造设计](central-gateway-local-agent.md)：基于当前 AIGate 的
  改造方案、GitHub 项目快照和逐项差距。
- [LiteLLM](https://github.com/BerriAI/litellm)
- [Bifrost](https://github.com/maximhq/bifrost)
- [CliRelay](https://github.com/kittors/CliRelay)
- [Claude Code Router](https://github.com/musistudio/claude-code-router)
- [CC Switch](https://github.com/farion1231/cc-switch)
- [Toolport](https://github.com/btsouth/toolport)
- [Agent Router（原 Envoy AI Gateway）](https://github.com/theagentrouter/agent-router)
