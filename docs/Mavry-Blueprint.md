# Mavry Blueprint

> 目标：在不复制 `tutti-os/tutti` 源码、文案、图片、品牌、目录命名和实现细节的前提下，参考其产品逻辑与系统思路，复刻一套功能等价、边界更清晰、可长期演进的本地优先 AI 协作工作区。

## 1. 产品名称建议

### 推荐名称：Mavry

建议只使用英文品牌名 **Mavry**；中文场景可以临时读作“马弗里”，但不建议把中文名作为主品牌。

推荐理由：

- 像 `Claude`、`Codex`、`Cursor` 一样短、轻、可记忆，不像功能说明书。
- `Mavry` 有一点 maverick 的听感：独立、主动、带一点开发者工具的锋利感，适合“本地优先 + 多 Agent 协作”的定位。
- 它不是 `Agent Hub`、`AI Workbench`、`协作台` 这种直白功能名，后续可以承载桌面端、CLI、Agent runtime、插件生态等更大的品牌叙事。
- 拼写干净，适合仓库名、CLI、包名和命令体系，例如 `mavry`、`mavryd`、`mavry workspace`、`mavry agent`。
- 与原项目 `Tutti` 的音乐语义保持距离，降低品牌与表达层面的相似度。
- 初步检索未发现与“AI 协作工作区 / Agent workspace”高度重合的强撞名；正式发布前仍需做 GitHub、npm、域名和商标核查。

### 备选名称

1. **Vexa**
   - 优点：短、锋利、有工具感，适合开发者产品。
   - 缺点：语义偏抽象，需要靠视觉和产品叙事建立记忆点。

2. **Nyra**
   - 优点：柔和、现代、接近 AI 助手品牌气质。
   - 缺点：可能更像单 Agent 产品，平台感略弱。

3. **Aster**
   - 优点：清爽、理性、带一点系统感和空间感。
   - 缺点：通用词属性更强，撞名概率需要重点核查。

4. **Vanta**
   - 优点：简短、高级、适合深色开发者工具品牌。
   - 缺点：已有知名安全与合规平台使用，不建议作为主选。

最终建议：产品名采用 **Mavry**。开源仓库可以叫 `mavry`；如果主仓库名已被占用，再考虑 `mavry-dev` 或 `mavry-workspace`。不要使用 `AI Workbench`、`Agent Hub`、`协作台` 这类功能描述型名字作为主品牌。

## 2. 复刻原则与合规边界

### 2.1 可以参考的内容

可以参考原项目的产品方向、功能分类、架构思想和交互逻辑，包括：

- 本地优先桌面工作区。
- 多 Agent 共享上下文。
- 桌面壳 + 本地 daemon 的架构。
- 通过 OpenAPI 和 WebSocket 连接 UI 与本地业务核心。
- Agent 会话、文件、终端、任务、应用中心、工作台节点等功能组合。
- “事件流只做更新信号，权威状态通过 HTTP/数据库读取”的状态同步思想。
- 将业务逻辑放在 daemon、将 UI 与桌面能力放在 Electron 的分层思路。

### 2.2 不能复制的内容

为了避免抄袭和后续法律/品牌风险，必须禁止：

- 不复制原仓库源码。
- 不复制原项目目录结构、文件名组合和内部模块命名。
- 不复制原 README、文档、UI 文案、错误文案、说明文案。
- 不复制原图片、图标、截图、banner、视觉资产。
- 不复制品牌名、产品名、Logo、域名、包名、协议中明显带原品牌的字段。
- 不逐字复刻 API 路径、DTO 字段、事件 topic、数据库表结构。
- 不把原项目的 generated code、schema、OpenAPI、测试用例作为起点。

### 2.3 推荐的 clean-room 做法

1. 由产品/架构文档描述“要实现什么”和“为什么这样做”。
2. 新项目从空仓库开始建模。
3. API、数据库、事件协议、UI 文案全部重新命名和重新设计。
4. 只把原项目作为竞品/参考系统，不作为代码来源。
5. 每个模块写自己的测试，用行为验证替代源码对照。

## 3. 产品定位

Mavry 是一个本地优先的 AI 协作工作区。它不是替代 Codex、Claude Code 或 Gemini，而是给这些 Agent 提供一个共同的工作台。

核心用户价值：

- 多个 Agent 可以围绕同一个项目连续工作。
- 用户不用反复复制上下文、文件、日志、任务和中间产物。
- Agent、文件、终端、任务、应用和输出都在同一个工作区内可引用。
- 桌面端负责交互与本机能力，daemon 负责本地业务状态、协议、持久化和 Agent 运行。

一句话定位：

> Mavry 是一个让多个 AI Agent 共享上下文、任务、文件和工具的本地优先桌面工作区。

## 4. 技术选型

保持原先结论：不换主语言。

### 4.1 桌面端

- Electron
- TypeScript
- React
- Vite 或 Electron Vite
- Tailwind CSS 或自建设计系统
- 状态管理建议：Zustand / Valtio / Redux Toolkit 三选一，避免混用过多状态库

选择理由：

- Web UI 生态成熟。
- Electron 的 preload、IPC、webview、多窗口、跨平台打包能力成熟。
- Agent 工作台包含复杂交互、富文本、虚拟列表、WebView、终端视图，React/TS 更合适。

### 4.2 本地 daemon

- Go
- SQLite
- OpenAPI
- WebSocket
- PTY/terminal 支持
- 本地进程管理

选择理由：

- Go 适合长驻本地服务、跨平台二进制、进程管理和高并发 IO。
- SQLite 适合本地优先、单机、可迁移的 durable state。
- Go daemon 可以被桌面端、CLI、未来浏览器/远程连接共同复用。

### 4.3 CLI

- Go
- 作为 daemon 的薄客户端
- 不直接实现业务逻辑

CLI 只负责：

- 读取本地 daemon endpoint。
- 携带 bearer token 调用 daemon。
- 渲染命令输出。
- 将外部命令转成 daemon 能理解的 capability call。

## 5. 总体架构

```text
Mavry Desktop
  Electron main
    - daemon supervisor
    - native host capabilities
    - IPC registration
    - update/log/window lifecycle
  preload
    - typed host bridge
    - backend bootstrap metadata
  renderer
    - dashboard
    - workspace window
    - workbench UI
    - agent UI
    - app center UI

Mavry Daemon
  HTTP API
  WebSocket event stream
  SQLite persistence
  Agent runtime adapters
  Workspace service
  File service
  Terminal service
  Workbench service
  App runtime service
  Task/issue service

Mavry CLI
  local endpoint discovery
  daemon command invocation
  terminal output rendering
```

### 5.1 核心分层规则

1. daemon 是唯一业务核心。
2. Electron main 只负责桌面生命周期、本机能力和 daemon 管理。
3. preload 只暴露明确的 typed API，不暴露通用 `invoke(channel, payload)`。
4. renderer 不发现 daemon endpoint，不管理 daemon 生命周期。
5. renderer feature 不直接访问 Electron API。
6. CLI 不绕过 daemon 调用 Agent runtime。
7. 所有 durable state 归 daemon 和 SQLite。

## 6. 主要模块设计

### 6.1 Desktop Shell

职责：

- 启动和停止 daemon。
- 读取 daemon listener 信息。
- 为 renderer 提供 backend config。
- 管理窗口、菜单、更新、日志导出。
- 提供文件选择、打开文件夹、剪贴板等本机能力。

优化要求：

- main 进程不能膨胀成业务层。
- IPC handler 保持薄，复杂流程下沉到 host service。
- 退出时等待 daemon 清理完成，避免孤儿进程。
- preload API 按能力拆分，例如 `runtime`、`files`、`windows`、`updates`。

### 6.2 Local Daemon

职责：

- 工作区、Agent、任务、应用、终端、文件、偏好设置的业务规则。
- SQLite migration 和数据持久化。
- 本地 HTTP API。
- WebSocket business event stream。
- Agent runtime 进程管理。
- CLI capability registry。

建议目录职责：

```text
daemon/
  cmd/mavryd/
  internal/bootstrap/
  internal/httpapi/
  internal/events/
  internal/workspace/
  internal/agent/
  internal/files/
  internal/terminal/
  internal/workbench/
  internal/apps/
  internal/tasks/
  internal/store/sqlite/
  internal/config/
  internal/logging/
```

优化要求：

- `cmd/mavryd` 只做启动。
- composition root 只做依赖装配，不写业务流程。
- HTTP 层只做 decode/encode/status mapping。
- service 层做用例编排。
- store 层做 SQLite 读写和 migration。
- domain model 不依赖 HTTP DTO。

### 6.3 Workspace

功能：

- 创建、打开、关闭、删除工作区。
- 绑定本地项目目录。
- 记录最近工作区。
- 工作区偏好、布局、最近文件、运行中的任务。

关键模型：

- Workspace
- WorkspaceRoot
- WorkspacePreference
- WorkspaceRecentItem

优化要求：

- UI 使用 logical path 显示和引用文件。
- daemon 内部负责 logical path 与真实绝对路径转换。
- 禁止 renderer 直接拼接本地路径进行业务判断。

### 6.4 Workbench

功能：

- 一个工作区内可打开多个节点。
- 节点类型包括 Agent、Terminal、Files、Browser/App、Task、Preview。
- 支持 dock、窗口化、最小化、激活、关闭、布局保存。

建议模型：

- WorkbenchSnapshot
- WorkbenchNode
- WorkbenchDockItem
- WorkbenchLayout
- WorkbenchLaunchIntent

优化要求：

- Snapshot schema 单独维护，支持版本 migration。
- 节点内部状态通过 `nodeState` 存放，但必须限制 shape，避免无限塞业务状态。
- Workbench 只保存布局和节点激活，不拥有各业务模块的 durable data。

### 6.5 Agent Runtime

功能：

- 支持多个 Agent provider。
- 管理 Agent 会话生命周期。
- 创建会话、发送输入、取消、恢复、设置更新、交互式问题响应。
- 捕获消息、工具调用、文件变化、审批请求、后台任务。
- 统一投影成产品内部 Agent Activity。

Provider adapter 初期建议：

- Codex adapter
- Claude Code adapter
- Generic ACP adapter
- 后续 Gemini/OpenCode adapter

核心接口：

```text
AgentRuntime
  CreateSession(input)
  SendInput(sessionId, input)
  Cancel(sessionId)
  Resume(sessionId)
  SubmitInteractive(sessionId, requestId, response)
  SubscribeEvents(sessionId)
```

优化要求：

- Provider 原始协议只存在 adapter 内部。
- daemon 内部统一使用 Mavry 自己的 activity model。
- UI 永远不直接消费 Codex/Claude 原始协议。
- 每个 adapter 独立测试，避免 provider-specific 行为污染通用 UI。

### 6.6 Agent Activity Store

功能：

- 持久化 Agent session。
- 持久化 message、turn、tool call、approval、generated file。
- 支持分页、按 workspace/provider/project 过滤。
- 支持 active session 快速读取。

优化要求：

- message 使用单调递增 version/sequence。
- UI 通过 after-version 拉取增量。
- WebSocket 只发 dirty signal。
- renderer reconnect 后必须重新 reconcile。
- optimistic message 只作为 UI overlay，不写入 durable base。

### 6.7 Agent GUI

功能：

- 会话列表。
- provider/agent target 选择。
- composer 富文本输入。
- `@` 引用工作区文件、历史会话、应用输出、任务。
- 消息时间线。
- 工具调用展示。
- 文件变更 summary。
- approval 和 interactive prompt。
- queued prompt。
- 会话 pin、隐藏、删除、打开新窗口。

重点优化：

原参考仓库中 Agent GUI controller 和 view 文件过大。复刻时必须从第一天拆开：

```text
agent-gui/
  runtime/
    AgentActivityRuntime.ts
  controller/
    AgentNodeController.ts
    ComposerController.ts
    ConversationSelectionController.ts
    PromptQueueController.ts
    ApprovalController.ts
  model/
    conversationProjection.ts
    composerState.ts
    providerTargetModel.ts
    messageGrouping.ts
  store/
    conversationListStore.ts
    sessionViewStore.ts
    composerDraftStore.ts
  ui/
    AgentNode.tsx
    AgentRail.tsx
    AgentComposer.tsx
    AgentTimeline.tsx
    AgentMessage.tsx
    ApprovalCard.tsx
    InteractivePrompt.tsx
```

硬性约束：

- 单个业务文件超过 800 行必须拆分。
- React 组件只负责渲染和 DOM 事件。
- 跨步骤流程放 controller/service。
- 派生数据放 selector/view-model。
- message projection 必须是纯函数并有测试。

### 6.8 Reference / Mention System

功能：

- `@` 引用 Agent 会话。
- `@` 引用文件。
- `@` 引用应用输出。
- `@` 引用任务/issue。
- `+` 添加文件或外部资源。

建议设计：

- ReferenceSource 接口。
- MentionProvider 接口。
- ReferenceResolver 接口。
- PromptSerializer 将富文本文档转为 Agent 输入。

优化要求：

- mention href 不存视觉信息。
- icon、label、metadata 通过 resolver 获取。
- 不把 provider ID、图标 URL、绝对路径随意塞进 prompt。
- 文件上传和本地路径解析必须由 host/daemon 负责。

### 6.9 Terminal

功能：

- 创建 terminal session。
- WebSocket 连接 PTY。
- resize。
- snapshot。
- close guard。
- 终端节点嵌入 Workbench。

优化要求：

- Terminal WebSocket 与 business event stream 分离。
- terminal byte stream 不混入通用事件协议。
- PTY 进程生命周期归 daemon。

### 6.10 File Manager

功能：

- 文件树。
- 最近文件。
- 搜索。
- 预览。
- 新建、写入、删除、移动、重命名、复制、上传。
- 从 Agent message 打开文件。

优化要求：

- daemon 做路径保护。
- 默认排除 `.git`、`node_modules`、隐藏目录、过大文件。
- 搜索结果要有评分和上限。
- 所有写操作要校验是否在 workspace root 内。

### 6.11 Git Patch

功能：

- Agent 产生文件变更 summary。
- UI 展示 diff。
- 用户可以 apply / revert。
- daemon 调用 git apply。

优化要求：

- patch 应基于 repo root 执行，而不是盲目使用 workspace root。
- Windows 路径需要统一规范化。
- apply/revert 需要返回结构化错误。

### 6.12 App Center

功能：

- 工作区应用列表。
- 内置应用。
- 本地导入应用。
- 安装、启动、停止、重启、卸载。
- 应用图标、日志、数据目录、运行状态。
- App 作为 Workbench 节点打开。

建议 manifest：

```json
{
  "schemaVersion": "mavry.app.v1",
  "appId": "app_xxx",
  "version": "0.1.0",
  "name": "Example App",
  "description": "A local workspace app.",
  "icon": {
    "type": "asset",
    "src": "icon.png"
  },
  "runtime": {
    "kind": "custom",
    "bootstrap": "bootstrap.sh",
    "healthcheckPath": "/healthz"
  }
}
```

优化要求：

- App 进程没有 daemon bearer token。
- App webview 不直接暴露全局高权限 bridge。
- App 数据、日志、运行目录分离。
- package 目录运行时只读。
- App stdout/stderr 必须落日志。

### 6.13 App Factory

功能：

- 用户输入需求。
- 选择 Agent target/model。
- daemon 创建 factory job。
- Agent 在 daemon 管理的 draft 目录生成 app package。
- daemon 验证 manifest、bootstrap、healthcheck。
- 用户发布。
- 发布后安装并打开。
- 支持失败重试、AI fix、rollback。

优化要求：

- Factory 生成的是 app package，不修改 Mavry 产品源码。
- Factory job 状态必须 durable。
- 验证失败保留日志和 draft。
- 发布生成新版本，保留最近版本用于 rollback。
- rollback 只回滚 app package，不回滚 app data。

### 6.14 Task / Issue Manager

功能：

- 从目标拆任务。
- 任务状态：todo、in_progress、blocked、done。
- 任务关联 Agent session。
- 任务输出、运行日志、附件。
- 工作区内聚合查看。

优化要求：

- Task 不是纯 UI 列表，daemon 持久化。
- Agent run 与 task 状态通过事件和 reconciliation 连接。
- 后续可扩展为多 Agent 编排入口。

### 6.15 Business Event Stream

功能：

- WebSocket route：`/events/ws` 或等价路径。
- 支持 subscribe、unsubscribe、publish intent、ping。
- server 推送 workspace/app/agent/task/preference 更新。

事件设计原则：

- schema-first。
- topic + version 唯一。
- envelope 与 payload 分离。
- Mavry 放 workspaceId 等上下文。
- server event 表示 authoritative change。
- client event 表示 intent，不绕过 daemon 业务规则。

优化要求：

- 不为每个模块单独造一套 SSE/WS。
- terminal byte stream 例外，保持独立。
- 事件 payload 不暴露 daemon 内部模型。
- TS/Go 类型从同一份 schema 生成。

## 7. 数据库规划

建议 SQLite 表按领域拆：

- `workspaces`
- `workspace_preferences`
- `workbench_snapshots`
- `agent_targets`
- `agent_sessions`
- `agent_messages`
- `agent_tool_calls`
- `agent_interactive_requests`
- `agent_generated_files`
- `tasks`
- `task_runs`
- `workspace_apps`
- `app_packages`
- `app_installations`
- `app_factory_jobs`
- `terminals`
- `managed_credentials`
- `event_cursors`

优化要求：

- 所有 migration 可重复执行。
- 表结构不要直接等同 API DTO。
- 大文本、附件、二进制内容优先文件存储，数据库存 metadata。
- session/message 查询必须有 workspaceId、sessionId、version 索引。
- App/Factory 日志不进数据库，只记录路径和摘要。

## 8. API 设计原则

### 8.1 HTTP API

推荐分组：

- `/health`
- `/preferences`
- `/workspaces`
- `/workspaces/{id}/workbench`
- `/workspaces/{id}/agents`
- `/workspaces/{id}/agent-sessions`
- `/workspaces/{id}/files`
- `/workspaces/{id}/terminals`
- `/workspaces/{id}/apps`
- `/workspaces/{id}/app-factory`
- `/workspaces/{id}/tasks`
- `/events/ws`

要求：

- OpenAPI 是 HTTP contract source of truth。
- 生成 TS client。
- 生成 Go server types。
- 错误返回结构化 code、message、developerMessage。
- 用户可见文案不从 daemon error 原文直出，由 UI i18n 映射。

### 8.2 WebSocket API

业务事件帧：

```text
client -> server
  subscribe
  unsubscribe
  publish
  ping

server -> client
  ready
  ack
  event
  error
  pong
```

终端流帧独立：

```text
input
output
resize
snapshot
exit
error
```

## 9. 前端架构优化

### 9.1 Renderer feature 结构

```text
renderer/features/<feature>/
  index.ts
  services/
    <Feature>Service.ts
    <Feature>Store.ts
    <Feature>Types.ts
    <Feature>Selectors.ts
  ui/
    <FeaturePanel>.tsx
    use<Feature>.ts
  model/
    pureModel.ts
```

规则：

- UI 不直接构造 daemon client。
- UI 不直接读 `window.Mavry`。
- Feature service 是命令和副作用边界。
- Store 是 UI state 边界。
- Selector 是派生数据边界。
- Model 是纯逻辑边界。

### 9.2 避免巨型组件

硬性指标：

- 单个 React 组件文件超过 500 行需要审查。
- 单个 controller/service 超过 800 行需要拆分。
- 单个测试文件超过 2000 行需要按行为拆分。

拆分优先级：

1. 纯函数 projection。
2. controller action。
3. view model builder。
4. UI 子组件。
5. store reducer。

### 9.3 性能策略

- 时间线使用 virtual list。
- 大消息 markdown 渲染做缓存。
- 只订阅当前视图需要的 store slice。
- Agent event 到达后不直接全量重载，先 dirty signal，再按 session/version reconcile。
- 大文件预览异步加载并限制大小。
- 文件搜索 debounce + 结果上限。

## 10. 安全与权限

### 10.1 本地 daemon 安全

- daemon 只监听 `127.0.0.1`。
- desktop 启动 daemon 时生成 per-run bearer token。
- token 写入权限受限的 listener info 文件。
- renderer 只拿到当前会话需要的 backend config。
- CLI 读取 listener info 调用 daemon。

### 10.2 App 安全

MVP 可以不做容器隔离，但必须有基础限制：

- 不注入 daemon token。
- 不暴露高权限 bridge。
- webview 禁止跨域乱跳。
- app 绑定 loopback 随机端口。
- app package validate 后才可发布。
- 所有 app process 可停止、可查看日志。

后续增强：

- 权限清单。
- 文件访问授权。
- 网络访问授权。
- 沙箱/容器/轻量 VM。
- App 签名和来源校验。

### 10.3 Agent 安全

- Agent 执行 cwd 必须明确。
- 危险操作需要 approval。
- 文件 patch apply/revert 需要用户确认。
- Agent 看到的引用内容要可追踪。
- 不把用户 token、daemon token、系统敏感路径注入 prompt。

## 11. 测试策略

### 11.1 Go daemon

必须覆盖：

- SQLite migration。
- workspace CRUD。
- path normalization 和越界保护。
- Agent session lifecycle。
- event stream subscribe/reconnect。
- terminal lifecycle。
- app manifest validation。
- app factory job state machine。
- git patch apply/revert。

命令建议：

```sh
go test ./...
go build ./...
```

### 11.2 TypeScript / React

必须覆盖：

- Agent message projection。
- Composer serialization。
- Mention selection 和 IME。
- Conversation list filtering/pagination。
- Workbench snapshot reducer。
- App Center view model。
- Event stream client reconnect。

命令建议：

```sh
pnpm lint
pnpm typecheck
pnpm test
pnpm build
```

### 11.3 集成测试

关键黑盒流程：

1. desktop 启动 daemon，读取 health。
2. 创建 workspace。
3. 打开 Agent 节点并创建 session。
4. 发送 prompt，收到消息更新。
5. 打开 terminal，输入命令，拿到输出。
6. 创建文件，搜索并预览。
7. 安装并启动 app。
8. App Factory 生成 draft，验证失败/成功路径。

## 12. 分期实施路线

### Phase 0：仓库初始化与工程基建

目标：

- 建立 monorepo。
- 配置 pnpm workspace。
- 配置 Go workspace。
- 配置 lint、format、typecheck、test。
- 建立 docs、architecture、conventions。

交付：

- 空桌面壳可启动。
- daemon health API 可访问。
- CLI 可调用 health。

### Phase 1：daemon + desktop 通信闭环

目标：

- desktop 管理 daemon。
- daemon listener info。
- per-run bearer token。
- renderer 通过 typed client 调用 daemon。
- 基础 event stream。

交付：

- desktop 打开后显示 daemon health 和连接状态。
- CLI 能找到 daemon 并调用 health。

### Phase 2：Workspace + Workbench

目标：

- 工作区 CRUD。
- 最近工作区。
- dashboard 和 workspace window。
- Workbench snapshot。
- Dock 和节点布局。

交付：

- 用户能选择本地目录创建 workspace。
- workspace 内能打开/关闭/移动基础节点。
- layout 重启后恢复。

### Phase 3：Files + Terminal

目标：

- 文件树、搜索、预览、写入。
- Terminal PTY + WebSocket。
- Files/Terminal 作为 Workbench 节点。

交付：

- 用户能在工作区内浏览文件、搜索文件、打开终端。
- 终端支持 resize 和 close guard。

### Phase 4：Agent Runtime MVP

目标：

- Agent target 模型。
- 至少一个 provider adapter。
- session 创建、输入、取消、消息持久化。
- Agent Activity API。
- Agent dirty event。

交付：

- 用户能在 workspace 内创建一个 Agent session。
- prompt 能发送，消息能持久化并刷新。

### Phase 5：Agent GUI 完整体验

目标：

- 会话列表。
- Composer 富文本。
- Mention/reference。
- Timeline。
- Tool call。
- Approval/interactive prompt。
- Generated files。

交付：

- 接近参考产品的核心 Agent 协作体验。
- UI 模块保持拆分，禁止巨型 controller。

### Phase 6：Task / Issue Manager

目标：

- 目标拆任务。
- 任务状态和运行记录。
- 任务关联 Agent session。
- 任务更新事件。

交付：

- 用户能把目标拆成任务，并让 Agent 执行/接续任务。

### Phase 7：App Center

目标：

- app manifest。
- app package install/start/stop。
- app webview node。
- logs/data/package folder。
- 内置 app。

交付：

- 用户能安装和打开本地 workspace app。

### Phase 8：App Factory

目标：

- factory job。
- Agent 生成 app package。
- validate + dry run。
- publish + rollback。
- job logs 和详情面板。

交付：

- 用户能用 Agent 创建一个可运行的 workspace app。

### Phase 9：打包、更新、诊断与稳定性

目标：

- Windows/macOS/Linux 打包。
- 日志导出。
- 自动更新策略。
- 崩溃恢复。
- 性能诊断。

交付：

- 可分发桌面版本。
- 用户遇到问题可以导出诊断包。

## 13. 复刻验收标准

### 13.1 功能等价验收

达到以下能力即可认为第一版复刻成功：

- 本地桌面 app。
- 本地 daemon。
- 多 workspace。
- Agent session 可持久化。
- Agent session 可跨窗口/重启继续。
- 文件、终端、工作台节点可用。
- App Center 可运行本地 app。
- App Factory 可生成并发布 app。
- CLI 可作为 daemon 能力入口。
- 业务事件流能驱动 UI 更新。

### 13.2 非抄袭验收

- 新仓库无原项目源码片段。
- 新 API 命名与 DTO 为自主设计。
- 新数据库 schema 为自主设计。
- 新 UI 文案为自主撰写。
- 新图标和视觉资产为自主设计。
- 文档只描述产品/架构，不复制原项目表达。

### 13.3 优化验收

- 没有 1 万行级 controller。
- Agent GUI 的核心 projection 有单元测试。
- daemon 和 desktop 分层没有业务泄漏。
- event stream 不承载完整 durable state。
- App Factory 不修改产品源码。
- App runner 不注入 daemon bearer token。

## 14. 近期决策建议

1. 产品名采用 **Mavry**，不再使用中文功能名作为主品牌。
2. 主栈保持 `Go + TypeScript + React + Electron`。
3. 第一个版本只做本地单人多 Agent，不做多人云协作。
4. 第一阶段优先打通 daemon、desktop、workspace、agent session。
5. App Factory 可以放到中后期，不要阻塞核心 Agent 工作区。
6. 所有协议先写 schema，再生成 client/server 类型。
7. 从第一天设置文件大小和模块边界红线，避免复刻时复制原项目的大文件复杂度。

## 15. 后续文档清单

建议接下来继续补这些文档：

- `docs/architecture/desktop-daemon-transport.md`
- `docs/architecture/agent-runtime.md`
- `docs/architecture/agent-gui.md`
- `docs/architecture/workbench.md`
- `docs/architecture/app-center.md`
- `docs/architecture/app-factory.md`
- `docs/conventions/non-copying-policy.md`
- `docs/conventions/module-size-boundaries.md`
- `docs/conventions/api-and-event-contracts.md`

多 Agent 执行拆分已补充到 `docs/Mavry-Agent-Execution-Plan.md`。这些 architecture/conventions 文档仍需按 phase 补齐，避免后续 Agent Runtime、Agent GUI、App Center 和 App Factory 并行时各自发明 contract。
