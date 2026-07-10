# Mavry Agent Execution Plan

> 结论：`Mavry-Blueprint.md` 已经适合作为产品与架构蓝图，但还不能单独作为多 Agent 并行执行计划。本文件补齐执行边界、并行 lane、依赖顺序、交付物、验收命令和 clean-room 约束。

## 1. 执行判定

当前状态：可以启动执行，但只建议启动 **Phase 0 到 Phase 2 的基础闭环**，不要让多个 Agent 同时实现 Phase 4 之后的 Agent GUI、App Factory 和打包发布。

原因：蓝图覆盖了功能面，但后续阶段依赖 API schema、事件协议、数据库 migration、provider adapter 细节和 UI contract。这些 contract 没有先落地时，并行 Agent 会各自发明一套模型，后面合并成本会很高。

推荐执行策略：

1. 先由一个架构/集成 Agent 建立空仓库、工程规则、contract 目录和 clean-room 协作规则。
2. 再并行启动 daemon、desktop shell、renderer/workbench 三条基础 lane。
3. Agent runtime 和 Agent GUI 在 workspace/workbench/event contract 稳定后开始。
4. App Center 和 App Factory 等核心体验跑通后再启动。
5. 打包、更新、诊断从 Phase 0 预留脚手架，Phase 9 完整实现。

## 2. 执行总原则

### 2.1 Clean-room 规则

所有执行 Agent 必须遵守：

- 不复制 `tutti-os/tutti` 的源码、注释、测试、schema、OpenAPI、事件 topic、数据库表结构、目录组合、UI 文案、图片、图标和品牌资产。
- 不把原仓库文件作为实现起点，不做逐文件迁移，不做变量名/函数名改皮。
- 可以参考产品功能、架构方向、状态同步思路和用户流程，但必须用 Mavry 自己的命名、contract 和测试重写。
- 每个 PR 或任务总结必须写明：参考的是行为目标，不是源码；新增 contract 和 schema 是自主设计。
- 如果某个 Agent 需要确认参考产品行为，只读公开说明、截图描述或本项目蓝图，不读实现文件。

### 2.2 开发顺序

Mavry 不做 big-bang 复刻。执行顺序必须围绕可运行的纵切片推进：

```text
Phase 0: repo + contracts + quality gates
   ↓
Phase 1: daemon health + desktop supervisor + CLI health
   ↓
Phase 2: workspace + workbench layout
   ↓
Phase 3: files + terminal
   ↓
Phase 4: agent runtime MVP + activity store
   ↓
Phase 5: agent GUI + mentions + approvals
   ↓
Phase 6: tasks + control center
   ↓
Phase 7: app center
   ↓
Phase 8: app factory
   ↓
Phase 9: packaging + updates + diagnostics
```

每个阶段必须满足：

- 有可运行入口。
- 有 schema 或接口边界。
- 有基础测试。
- 有集成 smoke 验证。
- 没有把业务逻辑塞进 Electron renderer 或 Electron main。

## 3. 先补齐的执行级文档

这些文档不是阻塞 Phase 0 的理由，但必须在对应 phase 开始前存在：

| 文档 | 最晚完成时间 | 作用 |
|---|---:|---|
| `docs/conventions/non-copying-policy.md` | Phase 0 | 给所有 Agent 的 clean-room 行为边界 |
| `docs/conventions/module-size-boundaries.md` | Phase 0 | 文件大小、依赖方向、拆分红线 |
| `docs/conventions/api-and-event-contracts.md` | Phase 0 | OpenAPI、事件 schema、错误格式和生成规则 |
| `docs/architecture/desktop-daemon-transport.md` | Phase 1 前 | daemon 启动、listener info、token、preload bridge |
| `docs/architecture/workbench.md` | Phase 2 前 | layout snapshot、node lifecycle、dock/window 行为 |
| `docs/architecture/agent-runtime.md` | Phase 4 前 | provider adapter、session 状态机、approval/interact 语义 |
| `docs/architecture/agent-gui.md` | Phase 5 前 | timeline projection、composer、mentions、approval UI |
| `docs/architecture/app-center.md` | Phase 7 前 | app manifest、安装、运行、日志、安全边界 |
| `docs/architecture/app-factory.md` | Phase 8 前 | factory job、draft、validate、publish、rollback |

## 4. 并行 Lane 设计

### Lane 0: Architecture And Integration

职责：

- 维护 contract source of truth。
- 建立 monorepo、workspace、scripts、CI 和 quality gates。
- 定义模块边界、生成规则、命名规则和 clean-room 检查。
- 审查其他 lane 的接口是否偏离 contract。

建议目录：

```text
docs/
contracts/
tools/
.github/
```

交付物：

- `docs/conventions/*`
- `contracts/openapi/*`
- `contracts/events/*`
- `tools/scripts/*`
- `package.json`、`pnpm-workspace.yaml`、`go.work`
- 基础 `lint/typecheck/test/build` 命令

验收：

```sh
pnpm lint
pnpm typecheck
pnpm test
go test ./...
go build ./...
```

### Lane A: Daemon Core

职责：

- Go daemon。
- SQLite migration。
- HTTP API。
- business event stream。
- workspace/workbench/files/tasks/apps/agents 的 service 边界。
- bearer token 校验与 listener info 读取。

建议目录：

```text
daemon/cmd/mavryd/
daemon/internal/bootstrap/
daemon/internal/httpapi/
daemon/internal/events/
daemon/internal/store/sqlite/
daemon/internal/workspace/
daemon/internal/workbench/
daemon/internal/files/
daemon/internal/terminal/
daemon/internal/agent/
daemon/internal/tasks/
daemon/internal/apps/
```

Phase 1 交付：

- `/health` 可用。
- daemon 只监听 `127.0.0.1`。
- bearer token 中间件可用。
- event stream 可连接并发送 `ready/ping/pong`。

Phase 2 交付：

- workspace CRUD。
- workbench snapshot 读写。
- migration 可重复执行。

验收：

```sh
go test ./daemon/...
go build ./daemon/...
```

### Lane B: Desktop Shell

职责：

- Electron main 管理 daemon 生命周期。
- 生成并保护 per-run bearer token。
- 写入 listener info。
- preload 暴露 typed host bridge。
- renderer 获取 backend config，但不直接发现 daemon。

建议目录：

```text
desktop/src/main/
desktop/src/preload/
desktop/src/shared/
```

交付物：

- desktop 启动时自动启动 daemon。
- daemon 异常退出时 UI 可见错误。
- 退出 desktop 时清理 daemon，避免孤儿进程。
- preload 不暴露通用 `invoke(channel, payload)`。

验收：

```sh
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/desktop test
pnpm --filter @mavry/desktop build
```

### Lane C: Renderer Shell And Workbench

职责：

- Dashboard。
- Workspace window。
- Workbench surface。
- Dock、node、layout snapshot。
- Feature service/store/selectors 基础结构。

建议目录：

```text
desktop/src/renderer/src/features/workspace/
desktop/src/renderer/src/features/workbench/
packages/workbench/
```

交付物：

- 用户能创建/打开 workspace。
- workspace 内可打开/关闭/移动基础节点。
- layout 重启后恢复。
- renderer 不直接访问 Electron API。

验收：

```sh
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/desktop test
pnpm --filter @mavry/workbench test
```

### Lane D: Files And Terminal

职责：

- 文件树、搜索、预览、写入。
- path normalization 和 workspace 越界保护。
- PTY session。
- terminal WebSocket。
- Files/Terminal workbench nodes。

建议目录：

```text
daemon/internal/files/
daemon/internal/terminal/
desktop/src/renderer/src/features/files/
desktop/src/renderer/src/features/terminal/
packages/workspace-files/
packages/workspace-terminal/
```

依赖：Lane A 的 workspace API，Lane C 的 workbench node contract。

交付物：

- 用户能浏览文件、搜索、预览。
- 所有写操作限制在 workspace root 内。
- 终端支持 create/input/output/resize/snapshot/close。
- terminal byte stream 独立于 business event stream。

验收：

```sh
go test ./daemon/internal/files ./daemon/internal/terminal
pnpm --filter @mavry/workspace-files test
pnpm --filter @mavry/workspace-terminal test
```

### Lane E: Agent Runtime

职责：

- agent target model。
- provider adapter interface。
- 至少一个 provider adapter。
- session lifecycle。
- activity persistence。
- cancel/resume/approval/interactive prompt。

建议目录：

```text
daemon/internal/agent/
daemon/internal/store/sqlite/
contracts/events/agent.*
contracts/openapi/agent.*
```

依赖：Lane A 的 daemon service 基础、event stream、SQLite migration。

Phase 4 MVP 交付：

- 用户能创建 agent session。
- 用户能发送 prompt。
- message/activity 可持久化。
- reconnect 后 UI 可按 version 增量读取。
- provider 原始协议不泄漏到 UI。

验收：

```sh
go test ./daemon/internal/agent ./daemon/internal/store/sqlite
```

### Lane F: Agent GUI And Reference System

职责：

- conversation list。
- composer。
- mention/reference picker。
- prompt serialization。
- timeline projection。
- tool call、generated files、approval、interactive prompt 展示。

建议目录：

```text
packages/agent-gui/
desktop/src/renderer/src/features/agent/
desktop/src/renderer/src/features/references/
```

依赖：Lane E 的 activity API 和 event contract，Lane C 的 workbench node contract。

交付物：

- message projection 是纯函数并有测试。
- composer serialization 有测试。
- approval 和 interactive prompt 可提交并更新状态。
- mention href 不存视觉信息，不直接存绝对路径。

验收：

```sh
pnpm --filter @mavry/agent-gui test
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/desktop test
```

### Lane G: Tasks And Control Center

职责：

- goal-to-tasks。
- task CRUD。
- task run。
- task 与 agent session 关联。
- control center 汇总 pending approvals、running sessions、blocked tasks。

建议目录：

```text
daemon/internal/tasks/
desktop/src/renderer/src/features/tasks/
desktop/src/renderer/src/features/control-center/
```

依赖：Lane E 的 session 状态、Lane F 的 approval projection。

交付物：

- 用户能创建任务、拆分目标、分配给 agent session。
- control center 能看到待审批、运行中、失败、阻塞状态。
- task 状态由 daemon 持久化，不只是 UI state。

验收：

```sh
go test ./daemon/internal/tasks
pnpm --filter @mavry/desktop test
```

### Lane H: App Center And App Factory

职责：

- app manifest。
- app package install/start/stop/uninstall。
- app webview node。
- logs/data/package 目录隔离。
- factory job、draft、validate、publish、rollback。

建议目录：

```text
daemon/internal/apps/
desktop/src/renderer/src/features/apps/
desktop/src/renderer/src/features/app-factory/
packages/app-runtime/
packages/app-cli/
```

依赖：Lane C 的 workbench node contract，Lane E 的 agent runtime。

交付物：

- app 进程没有 daemon bearer token。
- package 目录运行时只读。
- stdout/stderr 落日志。
- factory 只生成 app package，不修改 Mavry 产品源码。
- publish 生成版本，rollback 只回滚 app package。

验收：

```sh
go test ./daemon/internal/apps
pnpm --filter @mavry/app-runtime test
pnpm --filter @mavry/desktop test
```

### Lane I: QA, Security, Release

职责：

- smoke tests。
- boundary checks。
- i18n checks。
- package/release scripts。
- diagnostics export。
- security review。

建议目录：

```text
tools/scripts/
docs/release/
desktop/build/
.github/workflows/
```

依赖：从 Phase 0 开始参与，Phase 9 完整交付。

交付物：

- changed-target check。
- generated contract check。
- renderer/preload/electron boundary check。
- desktop packaging scripts。
- diagnostics export。

验收：

```sh
pnpm check:contracts
pnpm check:boundaries
pnpm check:i18n
pnpm build
```

## 5. 依赖表

| Lane | 可开始时间 | 依赖 | 是否可并行 |
|---|---|---|---|
| Lane 0 Architecture And Integration | 立即 | 无 | 先串行，之后持续参与 |
| Lane A Daemon Core | Phase 0 contract 骨架后 | Lane 0 | 可与 B/C 并行 |
| Lane B Desktop Shell | Phase 0 contract 骨架后 | Lane 0 | 可与 A/C 并行 |
| Lane C Renderer Shell And Workbench | Phase 0 UI 骨架后 | Lane 0 | 可与 A/B 并行 |
| Lane D Files And Terminal | Phase 2 workbench contract 后 | Lane A/C | 可与 E 前半并行 |
| Lane E Agent Runtime | Phase 1 daemon + event 后 | Lane A | 可与 D 并行，但不能早于 event contract |
| Lane F Agent GUI And Reference System | Phase 4 activity API 后 | Lane C/E | 与 E 后半串行更稳 |
| Lane G Tasks And Control Center | Phase 5 approval projection 后 | Lane E/F | 可与 H 的 App Center 前半并行 |
| Lane H App Center And App Factory | Phase 5 后，Factory 等 Phase 7 后 | Lane C/E | App Center 可并行，Factory 后置 |
| Lane I QA, Security, Release | 立即 | 无 | 持续并行 |

推荐并行方式：

```text
Round 1: Lane 0
Round 2: Lane A + Lane B + Lane C + Lane I
Round 3: Lane D + Lane E
Round 4: Lane F
Round 5: Lane G + Lane H(App Center)
Round 6: Lane H(App Factory) + Lane I(Release)
```

不要从第一天同时启动 Lane E/F/G/H。它们都会依赖 agent activity、reference、workbench 和 event contract，过早并行会制造大量冲突。

## 6. 每个 Agent 的任务 Brief 模板

发给其他 Agent 时建议使用这个模板：

```text
你负责 Mavry 的 <Lane 名称>。

必须遵守：
- 只参考 docs/Mavry-Blueprint.md 和 docs/Mavry-Agent-Execution-Plan.md。
- 不复制 tutti-os/tutti 的源码、schema、API、事件名、测试、文案和资产。
- 所有命名、contract、测试都按 Mavry 自己重新设计。

本次任务范围：
- Phase: <阶段>
- 负责目录：<目录列表>
- 不要修改：<其他 lane 的目录>
- 输入 contract：<OpenAPI/Event/Architecture 文档>
- 交付物：<明确列表>
- 验收命令：<命令列表>
- 完成后输出：改了什么、怎么验证、是否有 clean-room 风险、后续阻塞点。
```

## 7. 第一轮可派工任务

第一轮只派这些任务，避免多人同时发明核心 contract。

### Task 0.1: Repo Scaffold

Owner：Lane 0

交付：

- monorepo skeleton。
- `docs/conventions/non-copying-policy.md`。
- `docs/conventions/module-size-boundaries.md`。
- `docs/conventions/api-and-event-contracts.md`。
- `contracts/openapi/README.md`。
- `contracts/events/README.md`。
- 基础 scripts：`lint`、`typecheck`、`test`、`build`。

验收：

```sh
pnpm install --frozen-lockfile
pnpm lint
pnpm typecheck
pnpm test
go test ./...
```

### Task 1.1: Daemon Health And Auth Skeleton

Owner：Lane A

依赖：Task 0.1

交付：

- `mavryd` 启动。
- `/health`。
- loopback listener。
- bearer token middleware。
- listener info 读取结构。
- daemon structured error contract。

验收：

```sh
go test ./daemon/...
go build ./daemon/cmd/mavryd
```

### Task 1.2: Desktop Starts Daemon

Owner：Lane B

依赖：Task 0.1、Task 1.1 的 listener contract

交付：

- desktop 启动 daemon。
- desktop 停止 daemon。
- preload typed bridge。
- renderer 显示 daemon health。
- daemon crash 可见错误。

验收：

```sh
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/desktop test
pnpm --filter @mavry/desktop build
```

### Task 1.3: Renderer Dashboard Shell

Owner：Lane C

依赖：Task 0.1

交付：

- dashboard skeleton。
- workspace window skeleton。
- feature service/store/selector 结构。
- 不直接访问 `window` 或 Electron API。

验收：

```sh
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/desktop test
```

### Task 1.4: Contract And Boundary Checks

Owner：Lane I

依赖：Task 0.1

交付：

- generated contract check。
- renderer boundary check。
- preload API check。
- clean-room naming/content scan。

验收：

```sh
pnpm check:contracts
pnpm check:boundaries
```

## 8. 关键缺口

当前蓝图还缺这些执行级细节。它们不阻止 Phase 0/1 开始，但会阻止完整复刻：

1. Control Center 没有单独模块化。蓝图里有 Task/Issue Manager，但参考产品的“一处看所有待处理审批、运行任务、会话状态”的能力需要独立设计。
2. Goals to Tasks 没有完整状态机。需要定义 goal、task、assignment、agent run、blocked/done 的 durable relation。
3. Provider subscription / login / environment detection 还不够细。Agent target 模型有了，但用户如何连接已有 Codex/Claude 订阅、如何检测登录状态、如何展示异常，还需要文档。
4. Browser Node 只隐含在 Browser/App 节点里。需要单独规定 webview session、navigation、guest bridge 和安全策略。
5. i18n 和用户可见文案边界只提了一句。桌面产品必须从第一天规定文案 key、错误映射和 package i18n ownership。
6. Release pipeline 只有 Phase 9 概念。桌面应用必须尽早决定 Windows/macOS/Linux、签名、更新、诊断包的边界。
7. CI/CD 没有写成可执行 workflow。需要明确哪些检查是每个 PR 必跑，哪些是 nightly/full。
8. 数据库 migration 只有表清单，没有 version、rollback、测试 fixture 和兼容策略。
9. Event reconnect、cursor、gap handling 还需要细化。否则 Agent GUI 很容易在重连后显示旧状态或丢 approval。
10. App runtime 权限模型只够 MVP，需要在 App Factory 前补权限清单和日志/数据隔离细节。

## 9. 失败模式检查

| 流程 | 可能失败 | 必须处理方式 |
|---|---|---|
| desktop 启动 daemon | daemon 已存在、端口冲突、权限不足 | 读取 listener info，展示可恢复错误，允许重试 |
| daemon token | token 泄漏到 renderer/app | renderer 只拿 scoped config，app 不注入 daemon token |
| event stream | 断线后漏消息 | dirty signal + version reconcile，不靠 WS payload 当权威状态 |
| SQLite migration | migration 中断 | migration 幂等，启动前备份或事务保护 |
| workspace path | path traversal 写出 root | daemon 统一 normalize + root containment check |
| terminal | PTY 进程孤儿 | daemon owns lifecycle，desktop exit 做 cleanup |
| agent session | provider 卡死或退出 | session 状态持久化，cancel/recover 可见 |
| approval | approval RPC 断线 | pending approval durable，reconnect 后重投影 |
| app runtime | app 访问 daemon 或敏感文件 | 无 token、隔离目录、manifest validation |
| app factory | 生成物不可运行 | validate + dry run，保留 draft/log，允许 AI fix |
| package release | 打包成功但更新 metadata 错 | release smoke + latest metadata check |

## 10. 是否完整

最终判断：

- 作为产品/架构蓝图：完整度约 85%。
- 作为多 Agent 直接执行计划：原蓝图不完整，补上本文件后可执行 Phase 0 到 Phase 2。
- 作为完整复刻的端到端实施计划：还需要在 Phase 4、5、7、8 前补对应 architecture docs 和 schema。

建议现在就让其他 Agent 开始，但只分配第一轮任务：Task 0.1、Task 1.1、Task 1.2、Task 1.3、Task 1.4。等这轮合并后，再启动 Agent Runtime 和 Agent GUI。