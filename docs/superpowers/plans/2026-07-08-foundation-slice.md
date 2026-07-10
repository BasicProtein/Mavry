# Foundation Slice Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the initial Mavry repository skeleton plus a testable local daemon health/auth slice.

**Architecture:** The first slice creates stable contracts, policy checks, and a Go daemon using only the standard library. Root scripts run local checks without package downloads, while later desktop and renderer work can plug into the same contracts.

**Tech Stack:** Go, pnpm workspace metadata, Node.js standard library scripts, Markdown docs.

---

### Task 1: Project Guardrails

**Files:**
- Create: `docs/conventions/non-copying-policy.md`
- Create: `docs/conventions/module-size-boundaries.md`
- Create: `docs/conventions/api-and-event-contracts.md`
- Create: `contracts/openapi/README.md`
- Create: `contracts/events/README.md`

- [ ] **Step 1: Add policy docs**

Write concise engineering rules for source independence, module sizing, and contract ownership.

- [ ] **Step 2: Inspect docs**

Run: `rg --files docs contracts`
Expected: the new docs and contract readmes are listed.

### Task 2: Root Scripts

**Files:**
- Create: `package.json`
- Create: `pnpm-workspace.yaml`
- Create: `tools/scripts/policy-check.mjs`
- Create: `tools/scripts/policy-check.test.mjs`

- [ ] **Step 1: Write failing Node tests**

Cover text scanning and allowlist handling before adding the script implementation.

- [ ] **Step 2: Run test to verify failure**

Run: `pnpm test`
Expected: FAIL because the script module does not exist yet.

- [ ] **Step 3: Add root scripts and implementation**

Implement `lint`, `typecheck`, `test`, and `build` scripts without external packages.

- [ ] **Step 4: Run Node checks**

Run: `pnpm test`
Expected: PASS.

### Task 3: Daemon Health And Auth

**Files:**
- Create: `go.work`
- Create: `daemon/go.mod`
- Create: `daemon/cmd/mavryd/main.go`
- Create: `daemon/internal/httpapi/server_test.go`
- Create: `daemon/internal/httpapi/server.go`

- [ ] **Step 1: Write failing Go tests**

Cover `/health`, loopback listener defaults, and bearer-token behavior.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./daemon/...`
Expected: FAIL because `NewServer` is not defined.

- [ ] **Step 3: Implement minimal daemon server**

Use standard library HTTP handlers and structured JSON errors.

- [ ] **Step 4: Run Go checks**

Run: `go test ./daemon/...`
Expected: PASS.

Run: `go build ./daemon/cmd/mavryd`
Expected: PASS.

### Task 4: Full Slice Verification

**Files:**
- Modify only if checks expose a defect in files from Tasks 1-3.

- [ ] **Step 1: Run root checks**

Run: `pnpm lint`
Expected: PASS.

Run: `pnpm typecheck`
Expected: PASS.

Run: `pnpm test`
Expected: PASS.

Run: `pnpm build`
Expected: PASS.

- [ ] **Step 2: Summarize current scope**

Report what exists, what was verified, and what remains for later phases.
