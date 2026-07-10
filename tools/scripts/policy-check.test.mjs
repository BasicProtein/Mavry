import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { spawnSync } from "node:child_process";
import test from "node:test";
import { fileURLToPath } from "node:url";

import * as policyCheck from "./policy-check.mjs";

const {
  containsDisallowedTerm,
  findTextFiles,
  verifyEventContracts,
  verifyI18n,
  verifyBoundaries,
  verifyContracts,
  verifyArchitectureDocs,
  shouldIgnorePath,
} = policyCheck;

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const blockedPlanningWord = String.fromCodePoint(0x53c2, 0x8003);
const blockedDeliveryWord = String.fromCodePoint(0x590d, 0x523b);

test("detects blocked Chinese planning terms in product files", () => {
  assert.equal(containsDisallowedTerm(`这个实现不能出现${blockedPlanningWord}二字`), true);
  assert.equal(containsDisallowedTerm(`这个实现不能出现${blockedDeliveryWord}二字`), true);
});

test("allows ordinary Mavry implementation text", () => {
  assert.equal(containsDisallowedTerm("Mavry local daemon health endpoint"), false);
});

test("ignores user-provided constraint documents during product scan", () => {
  assert.equal(shouldIgnorePath("docs/Mavry-Blueprint.md"), true);
  assert.equal(shouldIgnorePath("docs/Mavry-Agent-Execution-Plan.md"), true);
});

test("finds markdown and source-like text files", () => {
  const files = findTextFiles([
    "README.md",
    "daemon/internal/httpapi/server.go",
    "desktop/src/main/index.ts",
    "assets/logo.png",
  ]);

  assert.deepEqual(files, [
    "README.md",
    "daemon/internal/httpapi/server.go",
    "desktop/src/main/index.ts",
  ]);
});

test("reports missing contract files", () => {
  const missing = verifyContracts("does-not-exist");

  assert.ok(missing.includes("contracts/events/envelope.schema.json"));
  assert.ok(missing.includes("contracts/openapi/health.openapi.json"));
});

test("event schemas declare dirty topics and stream status fields", () => {
  assert.deepEqual(verifyEventContracts(ROOT), []);
});

test("i18n gate requires user-facing message ownership", () => {
  assert.deepEqual(verifyI18n(ROOT), []);
});

test("agents contract exposes target detection schema", () => {
  const issues = policyCheck.verifyAgentsOpenAPI?.(ROOT) ?? ["agents contract checker missing"];

  assert.deepEqual(issues, []);
});

test("agents contract check reports missing target detection fields", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "agents.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/agent-targets": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AgentTarget" },
                    },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          AgentTarget: {
            required: ["id", "provider", "target", "label", "status", "command"],
            properties: {
              id: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              label: { type: "string" },
              status: { type: "string" },
              command: { type: "string" },
              commandPath: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAgentsOpenAPI(tempRoot);

  assert.ok(issues.includes("AgentTarget missing property: statusReason"));
  assert.ok(issues.includes("AgentTarget missing property: detectedBy"));
  assert.ok(issues.includes("AgentTarget missing property: authStatus"));
  assert.ok(issues.includes("AgentTarget missing property: checkedBy"));
  assert.ok(issues.includes("AgentTarget status must enumerate available and setup_required"));
});

test("agents contract check reports missing session failure fields", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "agents.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/agent-targets": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AgentTarget" },
                    },
                  },
                },
              },
            },
          },
        },
        "/workspaces/{workspaceId}/agent-sessions": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AgentSession" },
                    },
                  },
                },
              },
            },
          },
          post: {
            responses: {
              201: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AgentSession" },
                  },
                },
              },
            },
          },
        },
        "/agent-sessions/{sessionId}/resume": {
          post: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AgentSession" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          AgentTarget: {
            required: ["id", "provider", "target", "label", "status", "authStatus", "command"],
            properties: {
              id: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              label: { type: "string" },
              status: { type: "string", enum: ["available", "setup_required"] },
              authStatus: { type: "string", enum: ["unknown", "signed_in", "action_required"] },
              statusReason: { type: "string" },
              command: { type: "string" },
              commandPath: { type: "string" },
              detectedBy: { type: "string", enum: ["path", "builtin"] },
              checkedBy: { type: "string", enum: ["provider"] },
            },
          },
          AgentSession: {
            required: ["id", "workspaceId", "provider", "target", "status", "pinned", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              status: { type: "string", enum: ["active", "canceled", "hidden", "deleted"] },
              pinned: { type: "boolean" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAgentsOpenAPI(tempRoot);

  assert.ok(issues.includes("AgentSession missing property: statusReason"));
  assert.ok(issues.includes("AgentSession status must enumerate failed lifecycle state"));
});

test("agents contract check reports missing waiting requests schema", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "agents.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/agent-targets": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AgentTarget" },
                    },
                  },
                },
              },
            },
          },
        },
        "/workspaces/{workspaceId}/agent-sessions": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AgentSession" },
                    },
                  },
                },
              },
            },
          },
          post: {
            responses: {
              201: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AgentSession" },
                  },
                },
              },
            },
          },
        },
        "/agent-sessions/{sessionId}/requests": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { type: "object" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          AgentTarget: {
            required: ["id", "provider", "target", "label", "status", "authStatus", "command"],
            properties: {
              id: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              label: { type: "string" },
              status: { type: "string", enum: ["available", "setup_required"] },
              authStatus: { type: "string", enum: ["unknown", "signed_in", "action_required"] },
              statusReason: { type: "string" },
              command: { type: "string" },
              commandPath: { type: "string" },
              detectedBy: { type: "string", enum: ["path", "builtin"] },
              checkedBy: { type: "string", enum: ["provider"] },
            },
          },
          AgentSession: {
            required: ["id", "workspaceId", "provider", "target", "status", "pinned", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              status: { type: "string", enum: ["active", "waiting", "canceled", "failed", "hidden", "deleted"] },
              statusReason: { type: "string" },
              pinned: { type: "boolean" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAgentsOpenAPI(tempRoot);

  assert.ok(issues.includes("GET /agent-sessions/{sessionId}/requests must return AgentRequests"));
  assert.ok(issues.includes("missing AgentRequests schema"));
  assert.ok(issues.includes("missing AgentApproval schema"));
  assert.ok(issues.includes("missing AgentInteractivePrompt schema"));
});

test("agents contract check reports missing message and request action schemas", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "agents.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/agent-targets": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AgentTarget" },
                    },
                  },
                },
              },
            },
          },
        },
        "/workspaces/{workspaceId}/agent-sessions": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AgentSession" },
                    },
                  },
                },
              },
            },
          },
          post: {
            responses: {
              201: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AgentSession" },
                  },
                },
              },
            },
          },
        },
        "/agent-sessions/{sessionId}/messages": { get: { responses: { 200: { description: "messages" } } } },
        "/agent-sessions/{sessionId}/input": { post: { responses: { 200: { description: "messages" } } } },
        "/agent-sessions/{sessionId}/tool-calls": { post: { responses: { 201: { description: "tool" } } } },
        "/agent-sessions/{sessionId}/generated-files": { post: { responses: { 201: { description: "file" } } } },
        "/agent-sessions/{sessionId}/requests": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AgentRequests" },
                  },
                },
              },
            },
          },
        },
        "/agent-sessions/{sessionId}/approvals": { post: { responses: { 201: { description: "approval" } } } },
        "/agent-approvals/{approvalId}/resolve": { post: { responses: { 200: { description: "approval" } } } },
        "/agent-sessions/{sessionId}/interactive": { post: { responses: { 201: { description: "prompt" } } } },
        "/agent-interactive/{promptId}/answer": { post: { responses: { 200: { description: "prompt" } } } },
      },
      components: {
        schemas: {
          AgentTarget: {
            required: ["id", "provider", "target", "label", "status", "authStatus", "command"],
            properties: {
              id: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              label: { type: "string" },
              status: { type: "string", enum: ["available", "setup_required"] },
              authStatus: { type: "string", enum: ["unknown", "signed_in", "action_required"] },
              statusReason: { type: "string" },
              command: { type: "string" },
              commandPath: { type: "string" },
              detectedBy: { type: "string", enum: ["path", "builtin"] },
              checkedBy: { type: "string", enum: ["provider"] },
            },
          },
          AgentSession: {
            required: ["id", "workspaceId", "provider", "target", "status", "pinned", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              status: { type: "string", enum: ["active", "waiting", "canceled", "failed", "hidden", "deleted"] },
              statusReason: { type: "string" },
              pinned: { type: "boolean" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
          AgentRequests: {
            required: ["approvals", "interactive"],
            properties: {
              approvals: { type: "array", items: { $ref: "#/components/schemas/AgentApproval" } },
              interactive: { type: "array", items: { $ref: "#/components/schemas/AgentInteractivePrompt" } },
            },
          },
          AgentApproval: {
            properties: {
              id: { type: "string" },
              sessionId: { type: "string" },
              kind: { type: "string" },
              summary: { type: "string" },
              status: { type: "string" },
              createdAt: { type: "string" },
              resolvedAt: { type: "string" },
            },
          },
          AgentInteractivePrompt: {
            properties: {
              id: { type: "string" },
              sessionId: { type: "string" },
              question: { type: "string" },
              choices: { type: "array" },
              status: { type: "string" },
              answer: { type: "string" },
              createdAt: { type: "string" },
              answeredAt: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAgentsOpenAPI(tempRoot);

  assert.ok(issues.includes("GET /agent-sessions/{sessionId}/messages must return an array of AgentMessage"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/input must return an array of AgentMessage"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/tool-calls must return AgentToolCall"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/generated-files must return AgentGeneratedFile"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/approvals must return AgentApproval"));
  assert.ok(issues.includes("POST /agent-approvals/{approvalId}/resolve must return AgentApproval"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/interactive must return AgentInteractivePrompt"));
  assert.ok(issues.includes("POST /agent-interactive/{promptId}/answer must return AgentInteractivePrompt"));
  assert.ok(issues.includes("missing AgentMessage schema"));
  assert.ok(issues.includes("missing AgentToolCall schema"));
  assert.ok(issues.includes("missing AgentGeneratedFile schema"));
});

test("agents contract check reports missing request terminal states", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "agents.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: minimalAgentPaths(),
      components: {
        schemas: {
          ...minimalAgentSchemas(),
          AgentApproval: {
            properties: {
              id: { type: "string" },
              sessionId: { type: "string" },
              kind: { type: "string" },
              summary: { type: "string" },
              status: { type: "string", enum: ["pending", "approved", "denied"] },
              createdAt: { type: "string" },
            },
          },
          AgentInteractivePrompt: {
            properties: {
              id: { type: "string" },
              sessionId: { type: "string" },
              question: { type: "string" },
              choices: { type: "array" },
              status: { type: "string", enum: ["pending", "answered"] },
              createdAt: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAgentsOpenAPI(tempRoot);

  assert.ok(issues.includes("AgentApproval status must enumerate request lifecycle states"));
  assert.ok(issues.includes("AgentInteractivePrompt status must enumerate request lifecycle states"));
});

test("agents contract check reports missing request message links", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "agents.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: minimalAgentPaths(),
      components: {
        schemas: {
          ...minimalAgentSchemas(),
          AgentApproval: {
            properties: {
              id: { type: "string" },
              sessionId: { type: "string" },
              kind: { type: "string" },
              summary: { type: "string" },
              status: { type: "string", enum: ["pending", "approved", "denied", "canceled"] },
              createdAt: { type: "string" },
            },
          },
          AgentInteractivePrompt: {
            properties: {
              id: { type: "string" },
              sessionId: { type: "string" },
              question: { type: "string" },
              choices: { type: "array" },
              status: { type: "string", enum: ["pending", "answered", "canceled"] },
              createdAt: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAgentsOpenAPI(tempRoot);

  assert.ok(issues.includes("AgentApproval missing property: messageId"));
  assert.ok(issues.includes("AgentInteractivePrompt missing property: messageId"));
});

function minimalAgentPaths() {
  return {
    "/agent-targets": { get: { responses: { 200: { content: { "application/json": { schema: { type: "array", items: { $ref: "#/components/schemas/AgentTarget" } } } } } } } },
    "/workspaces/{workspaceId}/agent-sessions": { get: { responses: { 200: { content: { "application/json": { schema: { type: "array", items: { $ref: "#/components/schemas/AgentSession" } } } } } } }, post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/CreateAgentSessionRequest" } } } }, responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
    "/agent-sessions/{sessionId}/input": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/SendAgentInputRequest" } } } }, responses: { 200: { content: { "application/json": { schema: { type: "array", items: { $ref: "#/components/schemas/AgentMessage" } } } } } } } },
    "/agent-sessions/{sessionId}/messages": { get: { responses: { 200: { content: { "application/json": { schema: { type: "array", items: { $ref: "#/components/schemas/AgentMessage" } } } } } } } },
    "/agent-sessions/{sessionId}/tool-calls": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/RecordAgentToolCallRequest" } } } }, responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentToolCall" } } } } } } },
    "/agent-sessions/{sessionId}/generated-files": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/RecordAgentGeneratedFileRequest" } } } }, responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentGeneratedFile" } } } } } } },
    "/agent-sessions/{sessionId}/cancel": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/EmptyAgentActionRequest" } } } }, responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
    "/agent-sessions/{sessionId}/resume": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/EmptyAgentActionRequest" } } } }, responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
    "/agent-sessions/{sessionId}/pin": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/EmptyAgentActionRequest" } } } }, responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
    "/agent-sessions/{sessionId}/unpin": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/EmptyAgentActionRequest" } } } }, responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
    "/agent-sessions/{sessionId}/hide": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/EmptyAgentActionRequest" } } } }, responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
    "/agent-sessions/{sessionId}": { delete: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
    "/agent-sessions/{sessionId}/requests": { get: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentRequests" } } } } } } },
    "/agent-sessions/{sessionId}/approvals": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/CreateAgentApprovalRequest" } } } }, responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentApproval" } } } } } } },
    "/agent-approvals/{approvalId}/resolve": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/ResolveAgentApprovalRequest" } } } }, responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentApproval" } } } } } } },
    "/agent-sessions/{sessionId}/interactive": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/CreateAgentInteractiveRequest" } } } }, responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentInteractivePrompt" } } } } } } },
    "/agent-interactive/{promptId}/answer": { post: { requestBody: { content: { "application/json": { schema: { $ref: "#/components/schemas/AnswerAgentInteractiveRequest" } } } }, responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentInteractivePrompt" } } } } } } },
  };
}

function minimalAgentSchemas() {
  return {
    AgentTarget: { required: ["id", "provider", "target", "label", "status", "authStatus", "command"], properties: { id: { type: "string" }, provider: { type: "string" }, target: { type: "string" }, label: { type: "string" }, status: { type: "string", enum: ["available", "setup_required"] }, authStatus: { type: "string", enum: ["unknown", "signed_in", "action_required"] }, statusReason: { type: "string" }, command: { type: "string" }, commandPath: { type: "string" }, detectedBy: { type: "string", enum: ["path", "builtin"] }, checkedBy: { type: "string", enum: ["provider"] } } },
    AgentSession: { required: ["id", "workspaceId", "provider", "target", "status", "pinned", "createdAt", "updatedAt"], properties: { id: { type: "string" }, workspaceId: { type: "string" }, provider: { type: "string" }, target: { type: "string" }, status: { type: "string", enum: ["active", "waiting", "canceled", "failed", "hidden", "deleted"] }, statusReason: { type: "string" }, pinned: { type: "boolean" }, createdAt: { type: "string" }, updatedAt: { type: "string" } } },
    AgentRequests: { required: ["approvals", "interactive"], properties: { approvals: { type: "array", items: { $ref: "#/components/schemas/AgentApproval" } }, interactive: { type: "array", items: { $ref: "#/components/schemas/AgentInteractivePrompt" } } } },
    AgentMessage: { required: ["id", "sessionId", "version", "role", "text"], properties: { id: { type: "string" }, sessionId: { type: "string" }, version: { type: "integer" }, role: { type: "string" }, text: { type: "string" }, toolCalls: { type: "array", items: { $ref: "#/components/schemas/AgentToolCall" } }, generatedFiles: { type: "array", items: { $ref: "#/components/schemas/AgentGeneratedFile" } } } },
    AgentToolCall: { properties: { id: { type: "string" }, sessionId: { type: "string" }, messageId: { type: "string" }, name: { type: "string" }, status: { type: "string" }, summary: { type: "string" } } },
    AgentGeneratedFile: { properties: { id: { type: "string" }, sessionId: { type: "string" }, messageId: { type: "string" }, path: { type: "string" }, change: { type: "string" }, summary: { type: "string" } } },
    CreateAgentSessionRequest: { required: ["provider", "target"], properties: { provider: { type: "string" }, target: { type: "string" } } },
    SendAgentInputRequest: { required: ["text"], properties: { text: { type: "string" } } },
    RecordAgentToolCallRequest: { required: ["messageId", "name", "status", "summary"], properties: { messageId: { type: "string" }, name: { type: "string" }, status: { type: "string" }, summary: { type: "string" } } },
    RecordAgentGeneratedFileRequest: { required: ["messageId", "path", "change", "summary"], properties: { messageId: { type: "string" }, path: { type: "string" }, change: { type: "string" }, summary: { type: "string" } } },
    CreateAgentApprovalRequest: { required: ["kind", "summary"], properties: { kind: { type: "string" }, summary: { type: "string" } } },
    ResolveAgentApprovalRequest: { required: ["status"], properties: { status: { type: "string", enum: ["approved", "denied"] } } },
    CreateAgentInteractiveRequest: { required: ["question", "choices"], properties: { question: { type: "string" }, choices: { type: "array" } } },
    AnswerAgentInteractiveRequest: { required: ["answer"], properties: { answer: { type: "string" } } },
    EmptyAgentActionRequest: { required: [], properties: {} },
  };
}

test("agents contract check reports missing request body schemas", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "agents.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/agent-targets": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AgentTarget" },
                    },
                  },
                },
              },
            },
          },
        },
        "/workspaces/{workspaceId}/agent-sessions": { get: { responses: { 200: { content: { "application/json": { schema: { type: "array", items: { $ref: "#/components/schemas/AgentSession" } } } } } } }, post: { responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
        "/agent-sessions/{sessionId}/input": { post: { responses: { 200: { content: { "application/json": { schema: { type: "array", items: { $ref: "#/components/schemas/AgentMessage" } } } } } } } },
        "/agent-sessions/{sessionId}/messages": { get: { responses: { 200: { content: { "application/json": { schema: { type: "array", items: { $ref: "#/components/schemas/AgentMessage" } } } } } } } },
        "/agent-sessions/{sessionId}/tool-calls": { post: { responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentToolCall" } } } } } } },
        "/agent-sessions/{sessionId}/generated-files": { post: { responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentGeneratedFile" } } } } } } },
        "/agent-sessions/{sessionId}/cancel": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
        "/agent-sessions/{sessionId}/resume": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
        "/agent-sessions/{sessionId}/pin": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
        "/agent-sessions/{sessionId}/unpin": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
        "/agent-sessions/{sessionId}/hide": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
        "/agent-sessions/{sessionId}": { delete: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentSession" } } } } } } },
        "/agent-sessions/{sessionId}/requests": { get: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentRequests" } } } } } } },
        "/agent-sessions/{sessionId}/approvals": { post: { responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentApproval" } } } } } } },
        "/agent-approvals/{approvalId}/resolve": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentApproval" } } } } } } },
        "/agent-sessions/{sessionId}/interactive": { post: { responses: { 201: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentInteractivePrompt" } } } } } } },
        "/agent-interactive/{promptId}/answer": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AgentInteractivePrompt" } } } } } } },
      },
      components: {
        schemas: {
          AgentTarget: {
            required: ["id", "provider", "target", "label", "status", "authStatus", "command"],
            properties: {
              id: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              label: { type: "string" },
              status: { type: "string", enum: ["available", "setup_required"] },
              authStatus: { type: "string", enum: ["unknown", "signed_in", "action_required"] },
              statusReason: { type: "string" },
              command: { type: "string" },
              commandPath: { type: "string" },
              detectedBy: { type: "string", enum: ["path", "builtin"] },
              checkedBy: { type: "string", enum: ["provider"] },
            },
          },
          AgentSession: {
            required: ["id", "workspaceId", "provider", "target", "status", "pinned", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              status: { type: "string", enum: ["active", "waiting", "canceled", "failed", "hidden", "deleted"] },
              statusReason: { type: "string" },
              pinned: { type: "boolean" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
          AgentMessage: {
            required: ["id", "sessionId", "version", "role", "text"],
            properties: {
              id: { type: "string" },
              sessionId: { type: "string" },
              version: { type: "integer" },
              role: { type: "string" },
              text: { type: "string" },
              toolCalls: { type: "array", items: { $ref: "#/components/schemas/AgentToolCall" } },
              generatedFiles: { type: "array", items: { $ref: "#/components/schemas/AgentGeneratedFile" } },
            },
          },
          AgentToolCall: { properties: { id: { type: "string" }, sessionId: { type: "string" }, messageId: { type: "string" }, name: { type: "string" }, status: { type: "string" }, summary: { type: "string" } } },
          AgentGeneratedFile: { properties: { id: { type: "string" }, sessionId: { type: "string" }, messageId: { type: "string" }, path: { type: "string" }, change: { type: "string" }, summary: { type: "string" } } },
          AgentRequests: { required: ["approvals", "interactive"], properties: { approvals: { type: "array", items: { $ref: "#/components/schemas/AgentApproval" } }, interactive: { type: "array", items: { $ref: "#/components/schemas/AgentInteractivePrompt" } } } },
          AgentApproval: { properties: { id: { type: "string" }, sessionId: { type: "string" }, kind: { type: "string" }, summary: { type: "string" }, status: { type: "string" }, createdAt: { type: "string" } } },
          AgentInteractivePrompt: { properties: { id: { type: "string" }, sessionId: { type: "string" }, question: { type: "string" }, choices: { type: "array" }, status: { type: "string" }, createdAt: { type: "string" } } },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAgentsOpenAPI(tempRoot);

  assert.ok(issues.includes("POST /workspaces/{workspaceId}/agent-sessions must accept CreateAgentSessionRequest"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/input must accept SendAgentInputRequest"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/tool-calls must accept RecordAgentToolCallRequest"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/generated-files must accept RecordAgentGeneratedFileRequest"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/approvals must accept CreateAgentApprovalRequest"));
  assert.ok(issues.includes("POST /agent-approvals/{approvalId}/resolve must accept ResolveAgentApprovalRequest"));
  assert.ok(issues.includes("POST /agent-sessions/{sessionId}/interactive must accept CreateAgentInteractiveRequest"));
  assert.ok(issues.includes("POST /agent-interactive/{promptId}/answer must accept AnswerAgentInteractiveRequest"));
  assert.ok(issues.includes("missing CreateAgentSessionRequest schema"));
  assert.ok(issues.includes("missing SendAgentInputRequest schema"));
  assert.ok(issues.includes("missing EmptyAgentActionRequest schema"));
});

test("app factory contract exposes durable job logs", () => {
  const issues = policyCheck.verifyAppFactoryOpenAPI?.(ROOT) ?? ["app factory contract checker missing"];

  assert.deepEqual(issues, []);
});

test("apps contract exposes lifecycle routes and durable schemas", () => {
  const issues = policyCheck.verifyAppsOpenAPI?.(ROOT) ?? ["apps contract checker missing"];

  assert.deepEqual(issues, []);
});

test("apps contract check reports missing manifest permission boundary", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "apps.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/apps": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppInstallation" },
                    },
                  },
                },
              },
            },
          },
          post: {
            requestBody: {
              content: {
                "application/json": {
                  schema: { $ref: "#/components/schemas/AppInstallInput" },
                },
              },
            },
            responses: {
              201: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppInstallation" },
                  },
                },
              },
            },
          },
        },
        "/apps/{appId}/start": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AppInstallation" } } } } } } },
        "/apps/{appId}/stop": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AppInstallation" } } } } } } },
        "/apps/{appId}/restart": { post: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AppInstallation" } } } } } } },
        "/apps/{appId}": { delete: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AppInstallation" } } } } } } },
        "/apps/{appId}/logs": { get: { responses: { 200: { content: { "application/json": { schema: { $ref: "#/components/schemas/AppLogs" } } } } } } },
      },
      components: {
        schemas: {
          AppInstallInput: {
            required: ["packageDir"],
            properties: { packageDir: { type: "string" } },
          },
          AppInstallation: {
            required: ["id", "workspaceId", "packageDir", "manifest", "dataDir", "logDir", "runDir", "logs", "status", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              packageDir: { type: "string" },
              manifest: { $ref: "#/components/schemas/AppManifest" },
              dataDir: { type: "string" },
              logDir: { type: "string" },
              runDir: { type: "string" },
              logs: { $ref: "#/components/schemas/AppLogPaths" },
              runtimeUrl: { type: "string" },
              status: { type: "string", enum: ["stopped", "running", "uninstalled"] },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
          AppManifest: {
            required: ["schemaVersion", "appId", "version", "name", "runtime"],
            properties: {
              schemaVersion: { type: "string", enum: ["mavry.app.v1"] },
              appId: { type: "string" },
              version: { type: "string" },
              name: { type: "string" },
              runtime: { $ref: "#/components/schemas/AppRuntimeManifest" },
            },
          },
          AppRuntimeManifest: {
            required: ["kind", "bootstrap"],
            properties: {
              kind: { type: "string" },
              bootstrap: { type: "string" },
              healthcheckPath: { type: "string" },
              urlFile: { type: "string" },
            },
          },
          AppLogs: {
            required: ["appId", "stdout", "stderr", "stdoutPath", "stderrPath"],
            properties: {
              appId: { type: "string" },
              stdout: { type: "string" },
              stderr: { type: "string" },
              stdoutPath: { type: "string" },
              stderrPath: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAppsOpenAPI(tempRoot);

  assert.ok(issues.includes("AppManifest missing property: permissions"));
});

test("workbench contract exposes snapshot node state boundaries", () => {
  const issues = policyCheck.verifyWorkbenchOpenAPI?.(ROOT) ?? ["workbench contract checker missing"];

  assert.deepEqual(issues, []);
});

test("workbench contract check reports missing snapshot schemas", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "workbench.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/workbench": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { type: "object" },
                  },
                },
              },
            },
          },
          put: {
            requestBody: {
              content: {
                "application/json": {
                  schema: { type: "object" },
                },
              },
            },
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { type: "object" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {},
      },
    }),
  );

  const issues = policyCheck.verifyWorkbenchOpenAPI(tempRoot);

  assert.ok(issues.includes("GET /workbench must return WorkbenchSnapshot"));
  assert.ok(issues.includes("PUT /workbench must accept WorkbenchSnapshot"));
  assert.ok(issues.includes("PUT /workbench must return WorkbenchSnapshot"));
  assert.ok(issues.includes("missing WorkbenchSnapshot schema"));
});

test("workbench contract check reports missing node state limit", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "workbench.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/workbench": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/WorkbenchSnapshot" },
                  },
                },
              },
            },
          },
          put: {
            requestBody: {
              content: {
                "application/json": {
                  schema: { $ref: "#/components/schemas/WorkbenchSnapshot" },
                },
              },
            },
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/WorkbenchSnapshot" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          WorkbenchSnapshot: {
            type: "object",
            required: ["workspaceId", "version", "nodes"],
            properties: {
              workspaceId: { type: "string" },
              version: { type: "integer" },
              activeNode: { type: "string" },
              nodes: {
                type: "array",
                items: { $ref: "#/components/schemas/WorkbenchNode" },
              },
              updatedAt: { type: "string", format: "date-time" },
            },
          },
          WorkbenchNode: {
            type: "object",
            required: ["id", "kind"],
            properties: {
              id: { type: "string" },
              kind: { type: "string" },
              title: { type: "string" },
              state: {
                type: "object",
                additionalProperties: { type: "string" },
              },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyWorkbenchOpenAPI(tempRoot);

  assert.ok(issues.includes("WorkbenchNode state must limit entries to 16"));
});

test("workbench contract check reports missing node kind enum", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "workbench.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/workbench": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/WorkbenchSnapshot" },
                  },
                },
              },
            },
          },
          put: {
            requestBody: {
              content: {
                "application/json": {
                  schema: { $ref: "#/components/schemas/WorkbenchSnapshot" },
                },
              },
            },
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/WorkbenchSnapshot" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          WorkbenchSnapshot: {
            required: ["workspaceId", "version", "nodes"],
            properties: {
              workspaceId: { type: "string" },
              version: { type: "integer" },
              activeNode: { type: "string" },
              nodes: { type: "array", items: { $ref: "#/components/schemas/WorkbenchNode" } },
              updatedAt: { type: "string" },
            },
          },
          WorkbenchNode: {
            required: ["id", "kind"],
            properties: {
              id: { type: "string" },
              kind: { type: "string", enum: ["files", "terminal"] },
              title: { type: "string" },
              state: { type: "object", maxProperties: 16 },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyWorkbenchOpenAPI(tempRoot);

  assert.ok(issues.includes("WorkbenchNode kind must enumerate supported node types"));
});

test("contract command reports workbench contract issues", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "workbench.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/workbench": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { type: "object" },
                  },
                },
              },
            },
          },
        },
      },
    }),
  );

  const result = spawnSync(process.execPath, [path.join(ROOT, "tools/scripts/policy-check.mjs"), "--contracts", tempRoot], {
    encoding: "utf8",
  });

  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /workbench contract issue: GET \/workbench must return WorkbenchSnapshot/);
});

test("apps contract check reports missing lifecycle route", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "apps.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/apps": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppInstallation" },
                    },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          AppInstallation: {
            required: ["id", "workspaceId", "packageDir", "manifest", "dataDir", "logDir", "runDir", "logs", "status"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              packageDir: { type: "string" },
              manifest: { $ref: "#/components/schemas/AppManifest" },
              dataDir: { type: "string" },
              logDir: { type: "string" },
              runDir: { type: "string" },
              logs: { $ref: "#/components/schemas/AppLogPaths" },
              runtimeUrl: { type: "string" },
              status: { type: "string" },
            },
          },
          AppManifest: {
            required: ["appId", "version", "name"],
            properties: {
              appId: { type: "string" },
              version: { type: "string" },
              name: { type: "string" },
              runtime: { $ref: "#/components/schemas/AppRuntimeManifest" },
            },
          },
          AppRuntimeManifest: {
            required: [],
            properties: {
              kind: { type: "string" },
              bootstrap: { type: "string" },
              healthcheckPath: { type: "string" },
              urlFile: { type: "string" },
            },
          },
          AppLogs: {
            required: ["appId", "stdout", "stderr", "stdoutPath", "stderrPath"],
            properties: {
              appId: { type: "string" },
              stdout: { type: "string" },
              stderr: { type: "string" },
              stdoutPath: { type: "string" },
              stderrPath: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAppsOpenAPI(tempRoot);

  assert.ok(issues.includes("missing POST /apps/{appId}/start"));
  assert.ok(issues.includes("missing GET /apps/{appId}/logs"));
  assert.ok(issues.includes("install route must accept AppInstallInput"));
  assert.ok(issues.includes("missing AppInstallInput schema"));
  assert.ok(issues.includes("AppInstallation missing required field: createdAt"));
  assert.ok(issues.includes("AppInstallation missing property: updatedAt"));
  assert.ok(issues.includes("AppInstallation status must enumerate stopped, running, and uninstalled"));
  assert.ok(issues.includes("AppManifest missing required field: schemaVersion"));
  assert.ok(issues.includes("AppManifest missing required field: runtime"));
  assert.ok(issues.includes("AppRuntimeManifest missing required field: kind"));
  assert.ok(issues.includes("AppRuntimeManifest missing required field: bootstrap"));
});

test("app factory contract check reports missing durable job fields", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "app-factory.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/app-factory/jobs/{jobId}/logs": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppFactoryJobLog" },
                    },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          AppFactoryJob: {
            required: ["id", "workspaceId", "prompt", "provider", "target", "draftDir", "status"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              prompt: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              draftDir: { type: "string" },
              status: { type: "string" },
            },
          },
          AppFactoryJobLog: {
            required: ["id", "jobId", "sequence", "level", "message", "createdAt"],
            properties: {
              id: { type: "string" },
              jobId: { type: "string" },
              sequence: { type: "integer" },
              level: { type: "string" },
              message: { type: "string" },
              createdAt: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAppFactoryOpenAPI(tempRoot);

  assert.ok(issues.includes("AppFactoryJob missing property: agentSessionId"));
  assert.ok(issues.includes("AppFactoryJob missing property: manifest"));
  assert.ok(issues.includes("AppFactoryJob missing property: publishedVersions"));
  assert.ok(issues.includes("AppFactoryJob missing required field: createdAt"));
  assert.ok(issues.includes("AppFactoryJob missing required field: updatedAt"));
  assert.ok(issues.includes("AppFactoryJob status must enumerate app factory lifecycle states"));
  assert.ok(issues.includes("AppFactory embedded AppInstallation status must enumerate stopped, running, and uninstalled"));
  assert.ok(issues.includes("AppFactory embedded AppManifest schemaVersion must enumerate mavry.app.v1"));
});

test("app factory contract check reports missing create request schema", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "app-factory.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/app-factory/jobs": {
          post: {
            responses: {
              201: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/logs": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppFactoryJobLog" },
                    },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/repair": {
          post: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          AppFactoryJob: {
            required: ["id", "workspaceId", "prompt", "provider", "target", "draftDir", "status", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              prompt: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              agentSessionId: { type: "string" },
              draftDir: { type: "string" },
              status: { type: "string", enum: ["drafting", "validation_failed", "validated", "published", "rolled_back"] },
              validationError: { type: "string" },
              manifest: { type: "object" },
              installationId: { type: "string" },
              versionsDir: { type: "string" },
              activeVersionId: { type: "string" },
              publishedVersions: { type: "array" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
          AppFactoryJobLog: {
            required: ["id", "jobId", "sequence", "level", "message", "createdAt"],
            properties: {
              id: { type: "string" },
              jobId: { type: "string" },
              sequence: { type: "integer" },
              level: { type: "string" },
              message: { type: "string" },
              createdAt: { type: "string" },
            },
          },
          AppInstallation: {
            properties: {
              status: { type: "string", enum: ["stopped", "running", "uninstalled"] },
            },
          },
          AppManifest: {
            properties: {
              schemaVersion: { type: "string", enum: ["mavry.app.v1"] },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAppFactoryOpenAPI(tempRoot);

  assert.ok(issues.includes("create job route must accept CreateAppFactoryJobRequest"));
  assert.ok(issues.includes("missing CreateAppFactoryJobRequest schema"));
});

test("app factory contract check reports incomplete create request schema", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "app-factory.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/app-factory/jobs": {
          post: {
            requestBody: {
              content: {
                "application/json": {
                  schema: { $ref: "#/components/schemas/CreateAppFactoryJobRequest" },
                },
              },
            },
            responses: {
              201: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/logs": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppFactoryJobLog" },
                    },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/repair": {
          post: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          CreateAppFactoryJobRequest: {
            required: [],
            properties: {
              prompt: { type: "string" },
            },
          },
          AppFactoryJob: {
            required: ["id", "workspaceId", "prompt", "provider", "target", "draftDir", "status", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              prompt: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              agentSessionId: { type: "string" },
              draftDir: { type: "string" },
              status: { type: "string", enum: ["drafting", "validation_failed", "validated", "published", "rolled_back"] },
              validationError: { type: "string" },
              manifest: { type: "object" },
              installationId: { type: "string" },
              versionsDir: { type: "string" },
              activeVersionId: { type: "string" },
              publishedVersions: { type: "array" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
          AppFactoryJobLog: {
            required: ["id", "jobId", "sequence", "level", "message", "createdAt"],
            properties: {
              id: { type: "string" },
              jobId: { type: "string" },
              sequence: { type: "integer" },
              level: { type: "string" },
              message: { type: "string" },
              createdAt: { type: "string" },
            },
          },
          AppInstallation: {
            properties: {
              status: { type: "string", enum: ["stopped", "running", "uninstalled"] },
            },
          },
          AppManifest: {
            properties: {
              schemaVersion: { type: "string", enum: ["mavry.app.v1"] },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAppFactoryOpenAPI(tempRoot);

  assert.ok(issues.includes("CreateAppFactoryJobRequest missing required field: prompt"));
  assert.ok(issues.includes("CreateAppFactoryJobRequest missing property: provider"));
  assert.ok(issues.includes("CreateAppFactoryJobRequest missing property: target"));
});

test("app factory contract check reports missing repair route", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "app-factory.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/app-factory/jobs/{jobId}/logs": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppFactoryJobLog" },
                    },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          AppFactoryJob: {
            required: ["id", "workspaceId", "prompt", "provider", "target", "draftDir", "status", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              prompt: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              agentSessionId: { type: "string" },
              draftDir: { type: "string" },
              status: { type: "string" },
              validationError: { type: "string" },
              manifest: { type: "object" },
              installationId: { type: "string" },
              versionsDir: { type: "string" },
              activeVersionId: { type: "string" },
              publishedVersions: { type: "array" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
          AppFactoryJobLog: {
            required: ["id", "jobId", "sequence", "level", "message", "createdAt"],
            properties: {
              id: { type: "string" },
              jobId: { type: "string" },
              sequence: { type: "integer" },
              level: { type: "string" },
              message: { type: "string" },
              createdAt: { type: "string" },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAppFactoryOpenAPI(tempRoot);

  assert.ok(issues.includes("missing POST /app-factory/jobs/{jobId}/repair"));
});

test("app factory contract check reports missing lifecycle route contracts", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "app-factory.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/app-factory/jobs": {
          post: {
            requestBody: {
              content: {
                "application/json": {
                  schema: { $ref: "#/components/schemas/CreateAppFactoryJobRequest" },
                },
              },
            },
            responses: {
              201: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/logs": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppFactoryJobLog" },
                    },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/repair": {
          post: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          CreateAppFactoryJobRequest: {
            required: ["prompt"],
            properties: {
              prompt: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
            },
          },
          AppFactoryJob: {
            required: ["id", "workspaceId", "prompt", "provider", "target", "draftDir", "status", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              prompt: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              agentSessionId: { type: "string" },
              draftDir: { type: "string" },
              status: { type: "string", enum: ["drafting", "validation_failed", "validated", "published", "rolled_back"] },
              validationError: { type: "string" },
              manifest: { type: "object" },
              installationId: { type: "string" },
              versionsDir: { type: "string" },
              activeVersionId: { type: "string" },
              publishedVersions: { type: "array" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
          AppFactoryJobLog: {
            required: ["id", "jobId", "sequence", "level", "message", "createdAt"],
            properties: {
              id: { type: "string" },
              jobId: { type: "string" },
              sequence: { type: "integer" },
              level: { type: "string" },
              message: { type: "string" },
              createdAt: { type: "string" },
            },
          },
          AppInstallation: {
            properties: {
              status: { type: "string", enum: ["stopped", "running", "uninstalled"] },
            },
          },
          AppManifest: {
            properties: {
              schemaVersion: { type: "string", enum: ["mavry.app.v1"] },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAppFactoryOpenAPI(tempRoot);

  assert.ok(issues.includes("missing GET /workspaces/{workspaceId}/app-factory/jobs"));
  assert.ok(issues.includes("missing POST /app-factory/jobs/{jobId}/validate"));
  assert.ok(issues.includes("missing POST /app-factory/jobs/{jobId}/publish"));
  assert.ok(issues.includes("missing POST /app-factory/jobs/{jobId}/rollback"));
});

test("app factory contract check reports missing publication schemas", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const contractDir = path.join(tempRoot, "contracts", "openapi");
  fs.mkdirSync(contractDir, { recursive: true });
  fs.writeFileSync(
    path.join(contractDir, "app-factory.openapi.json"),
    JSON.stringify({
      openapi: "3.1.0",
      paths: {
        "/workspaces/{workspaceId}/app-factory/jobs": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppFactoryJob" },
                    },
                  },
                },
              },
            },
          },
          post: {
            requestBody: {
              content: {
                "application/json": {
                  schema: { $ref: "#/components/schemas/CreateAppFactoryJobRequest" },
                },
              },
            },
            responses: {
              201: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/validate": {
          post: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
              400: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryValidationError" },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/publish": {
          post: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryPublishResult" },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/rollback": {
          post: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryPublishResult" },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/logs": {
          get: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: {
                      type: "array",
                      items: { $ref: "#/components/schemas/AppFactoryJobLog" },
                    },
                  },
                },
              },
            },
          },
        },
        "/app-factory/jobs/{jobId}/repair": {
          post: {
            responses: {
              200: {
                content: {
                  "application/json": {
                    schema: { $ref: "#/components/schemas/AppFactoryJob" },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          CreateAppFactoryJobRequest: {
            required: ["prompt"],
            properties: {
              prompt: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
            },
          },
          AppFactoryJob: {
            required: ["id", "workspaceId", "prompt", "provider", "target", "draftDir", "status", "createdAt", "updatedAt"],
            properties: {
              id: { type: "string" },
              workspaceId: { type: "string" },
              prompt: { type: "string" },
              provider: { type: "string" },
              target: { type: "string" },
              agentSessionId: { type: "string" },
              draftDir: { type: "string" },
              status: { type: "string", enum: ["drafting", "validation_failed", "validated", "published", "rolled_back"] },
              validationError: { type: "string" },
              manifest: { type: "object" },
              installationId: { type: "string" },
              versionsDir: { type: "string" },
              activeVersionId: { type: "string" },
              publishedVersions: { type: "array" },
              createdAt: { type: "string" },
              updatedAt: { type: "string" },
            },
          },
          AppFactoryJobLog: {
            required: ["id", "jobId", "sequence", "level", "message", "createdAt"],
            properties: {
              id: { type: "string" },
              jobId: { type: "string" },
              sequence: { type: "integer" },
              level: { type: "string" },
              message: { type: "string" },
              createdAt: { type: "string" },
            },
          },
          AppInstallation: {
            properties: {
              status: { type: "string", enum: ["stopped", "running", "uninstalled"] },
            },
          },
          AppManifest: {
            properties: {
              schemaVersion: { type: "string", enum: ["mavry.app.v1"] },
            },
          },
        },
      },
    }),
  );

  const issues = policyCheck.verifyAppFactoryOpenAPI(tempRoot);

  assert.ok(issues.includes("AppFactoryJob publishedVersions must reference AppFactoryPublishedVersion"));
  assert.ok(issues.includes("missing AppFactoryPublishedVersion schema"));
  assert.ok(issues.includes("missing AppFactoryPublishResult schema"));
  assert.ok(issues.includes("missing AppFactoryValidationError schema"));
});

test("architecture documents pin lifecycle and safety boundaries", () => {
  const issues = verifyArchitectureDocs?.(ROOT) ?? ["architecture document checker missing"];

  assert.deepEqual(issues, []);
});

test("architecture document check reports missing app documents", () => {
  const tempRoot = fs.mkdtempSync(path.join(os.tmpdir(), "mavry-policy-"));
  const issues = verifyArchitectureDocs?.(tempRoot) ?? ["architecture document checker missing"];

  assert.ok(issues.includes("required architecture document missing: docs/architecture/app-factory.md"));
  assert.ok(issues.includes("required architecture document missing: docs/architecture/app-center.md"));
});

test("reports renderer files that cross the desktop boundary", () => {
  const files = [
    "desktop/src/renderer/src/App.tsx",
    "desktop/src/renderer/src/electronBridge.ts",
    "desktop/src/main/electronSupervisor.ts",
  ];

  assert.deepEqual(verifyBoundaries(files), ["desktop/src/renderer/src/electronBridge.ts"]);
});
