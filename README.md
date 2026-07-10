# Mavry

<p align="center">
  <a href="#english">English</a> ·
  <a href="#zh-cn">中文</a> ·
  <a href="#ko">한국어</a> ·
  <a href="#ja">日本語</a>
</p>

<a id="english"></a>

## English

Mavry is a local workspace for people who use coding agents and still need a sane way to manage the work.

Agent sessions are useful, but the work around them often gets scattered: a chat in one place, a terminal in another, files changing under your feet, approvals lost in history, and half-finished tasks that are hard to resume. Mavry keeps the moving parts close together so agent work is easier to review, continue, and ship.

### What Mavry brings together

- Agent sessions with provider and target state
- Workspace files, task runs, approvals, and action history
- Terminal panes with streamed output
- A workbench for panes, local web surfaces, and app views
- App Center for installing, starting, stopping, inspecting, and removing local app packages
- App Factory for turning a workspace prompt into a validated local app package
- Daemon-owned storage, HTTP APIs, OpenAPI contracts, and event contracts

### Current status

Mavry is in active development. This repository contains the foundation: a Go daemon, an Electron desktop shell, a thin CLI client, reusable agent UI modules, API contracts, event contracts, and policy checks that keep module boundaries clear.

### Quick start

```bash
pnpm install
pnpm typecheck
go test ./daemon/...
pnpm --filter @mavry/desktop start
```

Useful checks:

```bash
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/agent-gui typecheck
pnpm lint
```

### Project layout

| Path | Purpose |
| --- | --- |
| `daemon/` | Go daemon, local storage, HTTP routes, CLI client, agent runtime, task, terminal, file, app, and workbench services |
| `desktop/` | Electron shell, renderer workspace, pane controllers, sync clients, and desktop actions |
| `packages/agent-gui/` | Shared agent conversation, composer, provider target, request, and session projections |
| `contracts/openapi/` | HTTP API contracts |
| `contracts/events/` | Event envelope and frame contracts |
| `contracts/i18n/` | User-facing text catalog |
| `docs/architecture/` | Architecture notes for App Center and App Factory |
| `docs/conventions/` | Project conventions for text, boundaries, contracts, and implementation policy |
| `tools/scripts/` | Policy and contract checks |

### Read more

- [App Center architecture](docs/architecture/app-center.md)
- [App Factory architecture](docs/architecture/app-factory.md)
- [OpenAPI contracts](contracts/openapi/README.md)
- [Event contracts](contracts/events/README.md)
- [User-facing text convention](docs/conventions/user-facing-text.md)
- [Module boundary convention](docs/conventions/module-size-boundaries.md)

<a id="zh-cn"></a>

## 中文

Mavry 是一个本地工作区，给正在使用编程代理的人一个更稳的工作方式。

代理会写代码、看日志、跑命令，但真实工作经常被拆散：聊天在一个地方，终端在另一个地方，文件状态不断变化，审批记录沉在历史里，做到一半的任务很难接着处理。Mavry 把这些东西放回同一个工作区，让代理工作更容易继续、检查和交付。

### Mavry 放在一起管理的内容

- 带 provider 和 target 状态的代理会话
- 工作区文件、任务运行、审批和操作记录
- 带输出流的终端面板
- 用于面板、本地 web surface 和应用视图的 workbench
- App Center：安装、启动、停止、查看和移除本地应用包
- App Factory：把工作区提示词转成可验证的本地应用包
- daemon 管理的本地存储、HTTP API、OpenAPI 契约和事件契约

### 当前状态

Mavry 正在开发中。这个仓库已经包含基础骨架：Go daemon、Electron 桌面壳、轻量 CLI 客户端、可复用的代理 UI 模块、API 契约、事件契约，以及用于守住模块边界的检查脚本。

### 快速开始

```bash
pnpm install
pnpm typecheck
go test ./daemon/...
pnpm --filter @mavry/desktop start
```

常用检查：

```bash
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/agent-gui typecheck
pnpm lint
```

### 项目结构

| 路径 | 用途 |
| --- | --- |
| `daemon/` | Go daemon、本地存储、HTTP 路由、CLI 客户端、代理运行时、任务、终端、文件、应用和 workbench 服务 |
| `desktop/` | Electron 桌面壳、renderer 工作区、面板控制器、同步客户端和桌面动作 |
| `packages/agent-gui/` | 代理对话、输入框、provider target、请求和会话投影 |
| `contracts/openapi/` | HTTP API 契约 |
| `contracts/events/` | 事件 envelope 和 frame 契约 |
| `contracts/i18n/` | 面向用户的文案目录 |
| `docs/architecture/` | App Center 和 App Factory 架构说明 |
| `docs/conventions/` | 文案、边界、契约和实现约束 |
| `tools/scripts/` | 策略和契约检查 |

### 延伸阅读

- [App Center 架构](docs/architecture/app-center.md)
- [App Factory 架构](docs/architecture/app-factory.md)
- [OpenAPI 契约](contracts/openapi/README.md)
- [事件契约](contracts/events/README.md)
- [用户文案约定](docs/conventions/user-facing-text.md)
- [模块边界约定](docs/conventions/module-size-boundaries.md)

<a id="ko"></a>

## 한국어

Mavry는 코딩 에이전트를 쓰는 개발자가 작업 흐름을 잃지 않도록 돕는 로컬 워크스페이스입니다.

에이전트 세션은 강력하지만, 실제 작업은 쉽게 흩어집니다. 대화는 한곳에 있고, 터미널은 다른 곳에 있으며, 파일은 계속 바뀌고, 승인 기록은 채팅 기록 속에 묻힙니다. 중간에 멈춘 작업을 다시 이어가기도 어렵습니다. Mavry는 이 흐름을 한 워크스페이스 안에 모아 에이전트 작업을 더 쉽게 검토하고 이어갈 수 있게 합니다.

### Mavry가 함께 관리하는 것

- provider와 target 상태를 가진 에이전트 세션
- 워크스페이스 파일, 작업 실행, 승인, 액션 기록
- 출력 스트림을 가진 터미널 패널
- 패널, 로컬 web surface, 앱 뷰를 위한 workbench
- App Center: 로컬 앱 패키지 설치, 시작, 중지, 점검, 제거
- App Factory: 워크스페이스 프롬프트를 검증 가능한 로컬 앱 패키지로 변환
- daemon이 관리하는 로컬 저장소, HTTP API, OpenAPI 계약, 이벤트 계약

### 현재 상태

Mavry는 활발히 개발 중입니다. 이 저장소에는 Go daemon, Electron 데스크톱 셸, 얇은 CLI 클라이언트, 재사용 가능한 에이전트 UI 모듈, API 계약, 이벤트 계약, 모듈 경계를 지키는 정책 체크가 들어 있습니다.

### 빠른 시작

```bash
pnpm install
pnpm typecheck
go test ./daemon/...
pnpm --filter @mavry/desktop start
```

자주 쓰는 체크:

```bash
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/agent-gui typecheck
pnpm lint
```

### 프로젝트 구조

| 경로 | 목적 |
| --- | --- |
| `daemon/` | Go daemon, 로컬 저장소, HTTP 라우트, CLI 클라이언트, 에이전트 런타임, 작업, 터미널, 파일, 앱, workbench 서비스 |
| `desktop/` | Electron 셸, renderer 워크스페이스, 패널 컨트롤러, 동기화 클라이언트, 데스크톱 액션 |
| `packages/agent-gui/` | 에이전트 대화, composer, provider target, 요청, 세션 projection |
| `contracts/openapi/` | HTTP API 계약 |
| `contracts/events/` | 이벤트 envelope 및 frame 계약 |
| `contracts/i18n/` | 사용자에게 보이는 문구 카탈로그 |
| `docs/architecture/` | App Center와 App Factory 아키텍처 노트 |
| `docs/conventions/` | 문구, 경계, 계약, 구현 정책 |
| `tools/scripts/` | 정책 및 계약 체크 |

### 더 읽기

- [App Center architecture](docs/architecture/app-center.md)
- [App Factory architecture](docs/architecture/app-factory.md)
- [OpenAPI contracts](contracts/openapi/README.md)
- [Event contracts](contracts/events/README.md)
- [User-facing text convention](docs/conventions/user-facing-text.md)
- [Module boundary convention](docs/conventions/module-size-boundaries.md)

<a id="ja"></a>

## 日本語

Mavryは、コーディングエージェントを使う人のためのローカルワークスペースです。作業を見失わず、続きから進めやすくすることを狙っています。

エージェントは便利ですが、周辺の作業は散らばりがちです。チャットは別の場所、ターミナルも別の場所、ファイルは変わり続け、承認の履歴は会話の奥に埋もれます。途中で止まったタスクを再開するのも面倒です。Mavryはそれらをひとつのワークスペースに集め、エージェントの作業を確認しやすく、引き継ぎやすくします。

### Mavryがまとめて扱うもの

- providerとtargetの状態を持つエージェントセッション
- ワークスペースのファイル、タスク実行、承認、アクション履歴
- 出力ストリーム付きのターミナルペイン
- ペイン、ローカルweb surface、アプリビューのためのworkbench
- App Center: ローカルアプリパッケージのインストール、起動、停止、確認、削除
- App Factory: ワークスペースのプロンプトから検証可能なローカルアプリパッケージを作成
- daemon管理のローカルストレージ、HTTP API、OpenAPI契約、イベント契約

### 現在の状態

Mavryは現在開発中です。このリポジトリには、Go daemon、Electronデスクトップシェル、薄いCLIクライアント、再利用可能なエージェントUIモジュール、API契約、イベント契約、モジュール境界を守るためのポリシーチェックが含まれています。

### クイックスタート

```bash
pnpm install
pnpm typecheck
go test ./daemon/...
pnpm --filter @mavry/desktop start
```

よく使うチェック:

```bash
pnpm --filter @mavry/desktop typecheck
pnpm --filter @mavry/agent-gui typecheck
pnpm lint
```

### プロジェクト構成

| パス | 目的 |
| --- | --- |
| `daemon/` | Go daemon、ローカルストレージ、HTTPルート、CLIクライアント、エージェントランタイム、タスク、ターミナル、ファイル、アプリ、workbenchサービス |
| `desktop/` | Electronシェル、rendererワークスペース、ペインコントローラ、同期クライアント、デスクトップアクション |
| `packages/agent-gui/` | エージェント会話、composer、provider target、リクエスト、セッションprojection |
| `contracts/openapi/` | HTTP API契約 |
| `contracts/events/` | イベントenvelopeとframe契約 |
| `contracts/i18n/` | ユーザー向け文言カタログ |
| `docs/architecture/` | App CenterとApp Factoryのアーキテクチャノート |
| `docs/conventions/` | 文言、境界、契約、実装ポリシー |
| `tools/scripts/` | ポリシーと契約チェック |

### 詳しく読む

- [App Center architecture](docs/architecture/app-center.md)
- [App Factory architecture](docs/architecture/app-factory.md)
- [OpenAPI contracts](contracts/openapi/README.md)
- [Event contracts](contracts/events/README.md)
- [User-facing text convention](docs/conventions/user-facing-text.md)
- [Module boundary convention](docs/conventions/module-size-boundaries.md)
