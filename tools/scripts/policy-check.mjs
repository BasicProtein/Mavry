import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");

const DISALLOWED_TERMS = [
  String.fromCodePoint(0x53c2, 0x8003),
  String.fromCodePoint(0x590d, 0x523b),
];
const TEXT_EXTENSIONS = new Set([
  ".cjs",
  ".css",
  ".go",
  ".html",
  ".js",
  ".json",
  ".jsx",
  ".md",
  ".mjs",
  ".ts",
  ".tsx",
  ".yaml",
  ".yml",
]);

const IGNORED_DIRS = new Set([".git", "node_modules", "dist", "build", "coverage"]);
const ALLOWED_DOCS = new Set([
  "docs/Mavry-Agent-Execution-Plan.md",
  "docs/Mavry-Blueprint.md",
]);
const REQUIRED_EVENT_TOPICS = [
  "workspace.changed",
  "workbench.changed",
  "file.changed",
  "terminal.changed",
  "agent.session.changed",
  "agent.message.changed",
  "agent.request.changed",
  "task.changed",
  "task.run.changed",
  "app.changed",
  "app.factory.job.changed",
];
const REQUIRED_SERVER_FRAME_FIELDS = ["message", "afterCursor", "latestCursor"];
const REQUIRED_I18N_FILES = [
  "docs/conventions/user-facing-text.md",
  "contracts/i18n/en-US.json",
];
const REQUIRED_ARCHITECTURE_DOC_SECTIONS = {
  "docs/architecture/app-center.md": [
    "## Lifecycle",
    "daemon",
    "renderer",
    "install",
    "start",
    "stop",
    "restart",
    "logs",
    "app.changed",
    "package boundary",
  ],
  "docs/architecture/app-factory.md": [
    "## Lifecycle",
    "daemon",
    "renderer",
    "agent session",
    "validation",
    "publish",
    "rollback",
    "repair",
    "app.factory.job.changed",
    "workspace root",
  ],
};

export function containsDisallowedTerm(text) {
  return DISALLOWED_TERMS.some((term) => text.includes(term));
}

export function normalizePath(filePath) {
  return filePath.replaceAll("\\", "/");
}

export function shouldIgnorePath(filePath) {
  const normalized = normalizePath(filePath);
  return ALLOWED_DOCS.has(normalized);
}

export function findTextFiles(files) {
  return files.filter((file) => TEXT_EXTENSIONS.has(path.extname(file)));
}

function walk(dir, root = dir, output = []) {
  if (!fs.existsSync(dir)) {
    return output;
  }

  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory() && IGNORED_DIRS.has(entry.name)) {
      continue;
    }

    const fullPath = path.join(dir, entry.name);
    const relativePath = normalizePath(path.relative(root, fullPath));

    if (entry.isDirectory()) {
      walk(fullPath, root, output);
      continue;
    }

    output.push(relativePath);
  }

  return output;
}

export function scanFiles(rootDir = ROOT) {
  const allFiles = walk(rootDir);
  const textFiles = findTextFiles(allFiles).filter((file) => !shouldIgnorePath(file));
  const violations = [];

  for (const file of textFiles) {
    const content = fs.readFileSync(path.join(rootDir, file), "utf8");
    if (containsDisallowedTerm(content)) {
      violations.push(file);
    }
  }

  return violations;
}

export function verifyContracts(rootDir = ROOT) {
  const required = [
    "contracts/events/envelope.schema.json",
    "contracts/events/frames.schema.json",
    "contracts/events/README.md",
    "contracts/i18n/en-US.json",
    "contracts/openapi/app-factory.openapi.json",
    "contracts/openapi/agents.openapi.json",
    "contracts/openapi/apps.openapi.json",
    "contracts/openapi/files.openapi.json",
    "contracts/openapi/git-patches.openapi.json",
    "contracts/openapi/health.openapi.json",
    "contracts/openapi/tasks.openapi.json",
    "contracts/openapi/terminals.openapi.json",
    "contracts/openapi/README.md",
    "contracts/openapi/workbench.openapi.json",
    "contracts/openapi/workspaces.openapi.json",
    "docs/conventions/api-and-event-contracts.md",
    "docs/conventions/module-size-boundaries.md",
    "docs/conventions/non-copying-policy.md",
    "docs/conventions/user-facing-text.md",
    "packages/agent-gui/package.json",
    "packages/agent-gui/src/conversationProjection.mjs",
    "packages/agent-gui/src/requestProjection.mjs",
    "packages/agent-gui/src/promptSerializer.mjs",
  ];

  return required.filter((file) => !fs.existsSync(path.join(rootDir, file)));
}

export function verifyEventContracts(rootDir = ROOT) {
  const envelopePath = path.join(rootDir, "contracts/events/envelope.schema.json");
  const framesPath = path.join(rootDir, "contracts/events/frames.schema.json");
  const issues = [];

  if (!fs.existsSync(envelopePath) || !fs.existsSync(framesPath)) {
    return issues;
  }

  const envelope = JSON.parse(fs.readFileSync(envelopePath, "utf8"));
  const frames = JSON.parse(fs.readFileSync(framesPath, "utf8"));
  const declaredTopics = envelope.properties?.topic?.enum ?? [];
  for (const topic of REQUIRED_EVENT_TOPICS) {
    if (!declaredTopics.includes(topic)) {
      issues.push(`missing event topic: ${topic}`);
    }
  }

  const serverFrame = frames.oneOf?.find((frame) => frame.title === "ServerFrame") ?? {};
  const serverFields = serverFrame.properties ?? {};
  for (const field of REQUIRED_SERVER_FRAME_FIELDS) {
    if (!Object.hasOwn(serverFields, field)) {
      issues.push(`missing server frame field: ${field}`);
    }
  }

  return issues;
}

export function verifyI18n(rootDir = ROOT) {
  const issues = [];
  for (const file of REQUIRED_I18N_FILES) {
    if (!fs.existsSync(path.join(rootDir, file))) {
      issues.push(`required i18n file missing: ${file}`);
    }
  }

  const catalogPath = path.join(rootDir, "contracts/i18n/en-US.json");
  if (!fs.existsSync(catalogPath)) {
    return issues;
  }

  let catalog;
  try {
    catalog = JSON.parse(fs.readFileSync(catalogPath, "utf8"));
  } catch (error) {
    issues.push(`i18n catalog is not valid JSON: ${error.message}`);
    return issues;
  }

  if (!catalog || typeof catalog !== "object" || Array.isArray(catalog)) {
    issues.push("i18n catalog must be a JSON object");
    return issues;
  }

  for (const [key, value] of Object.entries(catalog)) {
    if (!/^[a-z][a-zA-Z0-9]*(\.[a-z][a-zA-Z0-9]*)+$/.test(key)) {
      issues.push(`i18n key must use dotted lower camel segments: ${key}`);
    }
    if (typeof value !== "string" || value.trim() === "") {
      issues.push(`i18n value must be a non-empty string: ${key}`);
    }
  }

  return issues;
}

export function verifyAppFactoryOpenAPI(rootDir = ROOT) {
  const issues = [];
  const contractPath = path.join(rootDir, "contracts/openapi/app-factory.openapi.json");
  if (!fs.existsSync(contractPath)) {
    return ["app factory OpenAPI file missing"];
  }

  let contract;
  try {
    contract = JSON.parse(fs.readFileSync(contractPath, "utf8"));
  } catch (error) {
    return [`app factory OpenAPI is not valid JSON: ${error.message}`];
  }

  const expectedRoutes = [
    ["GET", "/workspaces/{workspaceId}/app-factory/jobs", "array", "#/components/schemas/AppFactoryJob"],
    ["POST", "/workspaces/{workspaceId}/app-factory/jobs", "ref", "#/components/schemas/AppFactoryJob"],
    ["POST", "/app-factory/jobs/{jobId}/validate", "ref", "#/components/schemas/AppFactoryJob"],
    ["POST", "/app-factory/jobs/{jobId}/publish", "ref", "#/components/schemas/AppFactoryPublishResult"],
    ["POST", "/app-factory/jobs/{jobId}/rollback", "ref", "#/components/schemas/AppFactoryPublishResult"],
    ["GET", "/app-factory/jobs/{jobId}/draft/files", "array", "#/components/schemas/FileEntry"],
    ["DELETE", "/app-factory/jobs/{jobId}/draft/files", "ref", "#/components/schemas/FileEntry"],
    ["GET", "/app-factory/jobs/{jobId}/draft/files/preview", "ref", "#/components/schemas/FilePreview"],
    ["GET", "/app-factory/jobs/{jobId}/draft/files/search", "array", "#/components/schemas/FileSearchResult"],
    ["POST", "/app-factory/jobs/{jobId}/draft/files/write", "ref", "#/components/schemas/FileEntry"],
    ["POST", "/app-factory/jobs/{jobId}/draft/files/directory", "ref", "#/components/schemas/FileEntry"],
    ["POST", "/app-factory/jobs/{jobId}/draft/files/copy", "ref", "#/components/schemas/FileEntry"],
    ["POST", "/app-factory/jobs/{jobId}/draft/files/move", "ref", "#/components/schemas/FileEntry"],
  ];
  for (const [method, route, shape, ref] of expectedRoutes) {
    const operation = contract.paths?.[route]?.[method.toLowerCase()];
    if (!operation) {
      issues.push(`missing ${method} ${route}`);
      continue;
    }
    const schema = operation.responses?.["200"]?.content?.["application/json"]?.schema
      ?? operation.responses?.["201"]?.content?.["application/json"]?.schema;
    if (shape === "array") {
      if (schema?.type !== "array" || schema?.items?.$ref !== ref) {
        issues.push(`${method} ${route} must return an array of ${ref}`);
      }
      continue;
    }
    if (schema?.$ref !== ref) {
      issues.push(`${method} ${route} must return ${ref}`);
    }
  }

  function requireSchemaFields(schemaName, requiredFields) {
    const schema = contract.components?.schemas?.[schemaName];
    if (!schema) {
      issues.push(`missing ${schemaName} schema`);
      return undefined;
    }

    for (const field of requiredFields) {
      if (!schema.required?.includes(field)) {
        issues.push(`${schemaName} missing required field: ${field}`);
      }
      if (!Object.hasOwn(schema.properties ?? {}, field)) {
        issues.push(`${schemaName} missing property: ${field}`);
      }
    }

    return schema;
  }

  const createOperation = contract.paths?.["/workspaces/{workspaceId}/app-factory/jobs"]?.post;
  const createRequestSchema = createOperation?.requestBody?.content?.["application/json"]?.schema;
  if (createRequestSchema?.$ref !== "#/components/schemas/CreateAppFactoryJobRequest") {
    issues.push("create job route must accept CreateAppFactoryJobRequest");
  }
  if (!contract.components?.schemas?.CreateAppFactoryJobRequest) {
    issues.push("missing CreateAppFactoryJobRequest schema");
  } else {
    const createInput = contract.components.schemas.CreateAppFactoryJobRequest;
    if (!createInput.required?.includes("prompt")) {
      issues.push("CreateAppFactoryJobRequest missing required field: prompt");
    }
    for (const field of ["prompt", "provider", "target"]) {
      if (!Object.hasOwn(createInput.properties ?? {}, field)) {
        issues.push(`CreateAppFactoryJobRequest missing property: ${field}`);
      }
    }
  }

  const logsOperation = contract.paths?.["/app-factory/jobs/{jobId}/logs"]?.get;
  if (!logsOperation) {
    issues.push("missing GET /app-factory/jobs/{jobId}/logs");
  }
  const successSchema = logsOperation?.responses?.["200"]?.content?.["application/json"]?.schema;
  if (successSchema?.type !== "array" || successSchema?.items?.$ref !== "#/components/schemas/AppFactoryJobLog") {
    issues.push("job logs route must return an array of AppFactoryJobLog");
  }
  const repairOperation = contract.paths?.["/app-factory/jobs/{jobId}/repair"]?.post;
  if (!repairOperation) {
    issues.push("missing POST /app-factory/jobs/{jobId}/repair");
  }
  const repairSchema = repairOperation?.responses?.["200"]?.content?.["application/json"]?.schema;
  if (repairSchema?.$ref !== "#/components/schemas/AppFactoryJob") {
    issues.push("repair route must return AppFactoryJob");
  }

  const draftRequestBodyRoutes = [
    ["POST", "/app-factory/jobs/{jobId}/draft/files/write", "#/components/schemas/WriteAppFactoryDraftFileRequest"],
    ["POST", "/app-factory/jobs/{jobId}/draft/files/directory", "#/components/schemas/CreateAppFactoryDraftDirectoryRequest"],
    ["POST", "/app-factory/jobs/{jobId}/draft/files/copy", "#/components/schemas/CopyAppFactoryDraftFileRequest"],
    ["POST", "/app-factory/jobs/{jobId}/draft/files/move", "#/components/schemas/MoveAppFactoryDraftFileRequest"],
  ];
  for (const [method, route, ref] of draftRequestBodyRoutes) {
    const schema = contract.paths?.[route]?.[method.toLowerCase()]
      ?.requestBody?.content?.["application/json"]?.schema;
    if (schema?.$ref !== ref) {
      issues.push(`${method} ${route} must accept ${schemaNameFromRef(ref)}`);
    }
  }

  requireSchemaFields("AppFactoryJobLog", ["id", "jobId", "sequence", "level", "message", "createdAt"]);
  requireSchemaFields("FileEntry", ["name", "path", "kind", "bytes"]);
  requireSchemaFields("FilePreview", ["path", "content", "bytes"]);
  requireSchemaFields("FileSearchResult", ["path", "score"]);
  requireSchemaFields("WriteAppFactoryDraftFileRequest", ["path", "content"]);
  requireSchemaFields("CreateAppFactoryDraftDirectoryRequest", ["path"]);
  requireSchemaFields("CopyAppFactoryDraftFileRequest", ["fromPath", "toPath"]);
  requireSchemaFields("MoveAppFactoryDraftFileRequest", ["fromPath", "toPath"]);

  const jobSchema = contract.components?.schemas?.AppFactoryJob;
  if (!jobSchema) {
    issues.push("missing AppFactoryJob schema");
    return issues;
  }
  const requiredJobFields = [
    "id",
    "workspaceId",
    "prompt",
    "provider",
    "target",
    "draftDir",
    "status",
    "createdAt",
    "updatedAt",
  ];
  const optionalJobFields = [
    "agentSessionId",
    "validationError",
    "manifest",
    "installationId",
    "versionsDir",
    "activeVersionId",
    "publishedVersions",
  ];
  for (const field of requiredJobFields) {
    if (!jobSchema.required?.includes(field)) {
      issues.push(`AppFactoryJob missing required field: ${field}`);
    }
    if (!Object.hasOwn(jobSchema.properties ?? {}, field)) {
      issues.push(`AppFactoryJob missing property: ${field}`);
    }
  }
  for (const field of optionalJobFields) {
    if (!Object.hasOwn(jobSchema.properties ?? {}, field)) {
      issues.push(`AppFactoryJob missing property: ${field}`);
    }
  }
  if (jobSchema.properties?.publishedVersions?.items?.$ref !== "#/components/schemas/AppFactoryPublishedVersion") {
    issues.push("AppFactoryJob publishedVersions must reference AppFactoryPublishedVersion");
  }
  const jobStatusValues = jobSchema.properties?.status?.enum ?? [];
  for (const value of ["drafting", "validation_failed", "validated", "published", "rolled_back"]) {
    if (!jobStatusValues.includes(value)) {
      issues.push("AppFactoryJob status must enumerate app factory lifecycle states");
      break;
    }
  }

  const publishedVersionSchema = requireSchemaFields("AppFactoryPublishedVersion", ["id", "packageDir", "manifest", "publishedAt"]);
  if (publishedVersionSchema?.properties?.manifest?.$ref !== "#/components/schemas/AppManifest") {
    issues.push("AppFactoryPublishedVersion manifest must reference AppManifest");
  }

  const publishResultSchema = requireSchemaFields("AppFactoryPublishResult", ["job", "installation"]);
  if (publishResultSchema?.properties?.job?.$ref !== "#/components/schemas/AppFactoryJob") {
    issues.push("AppFactoryPublishResult job must reference AppFactoryJob");
  }
  if (publishResultSchema?.properties?.installation?.$ref !== "#/components/schemas/AppInstallation") {
    issues.push("AppFactoryPublishResult installation must reference AppInstallation");
  }

  const validationErrorSchema = requireSchemaFields("AppFactoryValidationError", ["code", "message", "job"]);
  if (validationErrorSchema?.properties?.job?.$ref !== "#/components/schemas/AppFactoryJob") {
    issues.push("AppFactoryValidationError job must reference AppFactoryJob");
  }

  const embeddedInstallationSchema = contract.components?.schemas?.AppInstallation;
  const embeddedInstallationStatuses = embeddedInstallationSchema?.properties?.status?.enum ?? [];
  for (const value of ["stopped", "running", "uninstalled"]) {
    if (!embeddedInstallationStatuses.includes(value)) {
      issues.push("AppFactory embedded AppInstallation status must enumerate stopped, running, and uninstalled");
      break;
    }
  }

  const embeddedManifestSchema = contract.components?.schemas?.AppManifest;
  const embeddedSchemaVersions = embeddedManifestSchema?.properties?.schemaVersion?.enum ?? [];
  if (!embeddedSchemaVersions.includes("mavry.app.v1")) {
    issues.push("AppFactory embedded AppManifest schemaVersion must enumerate mavry.app.v1");
  }
  if (!Object.hasOwn(embeddedManifestSchema?.properties ?? {}, "permissions")) {
    issues.push("AppFactory embedded AppManifest missing property: permissions");
  }
  const embeddedPermissionValues = embeddedManifestSchema?.properties?.permissions?.items?.enum ?? [];
  for (const value of ["storage.appData", "network.loopback"]) {
    if (!embeddedPermissionValues.includes(value)) {
      issues.push("AppFactory embedded AppManifest permissions must enumerate supported app permissions");
      break;
    }
  }

  return issues;
}

export function verifyAgentsOpenAPI(rootDir = ROOT) {
  const issues = [];
  const contractPath = path.join(rootDir, "contracts/openapi/agents.openapi.json");
  if (!fs.existsSync(contractPath)) {
    return ["agents OpenAPI file missing"];
  }

  let contract;
  try {
    contract = JSON.parse(fs.readFileSync(contractPath, "utf8"));
  } catch (error) {
    return [`agents OpenAPI is not valid JSON: ${error.message}`];
  }

  const targetsOperation = contract.paths?.["/agent-targets"]?.get;
  const targetsSchema = targetsOperation?.responses?.["200"]?.content?.["application/json"]?.schema;
  if (targetsSchema?.type !== "array" || targetsSchema?.items?.$ref !== "#/components/schemas/AgentTarget") {
    issues.push("GET /agent-targets must return an array of AgentTarget");
  }

  const sessionRoutes = [
    ["GET", "/workspaces/{workspaceId}/agent-sessions", "array"],
    ["POST", "/workspaces/{workspaceId}/agent-sessions", "ref"],
    ["POST", "/agent-sessions/{sessionId}/cancel", "ref"],
    ["POST", "/agent-sessions/{sessionId}/resume", "ref"],
    ["POST", "/agent-sessions/{sessionId}/pin", "ref"],
    ["POST", "/agent-sessions/{sessionId}/unpin", "ref"],
    ["POST", "/agent-sessions/{sessionId}/hide", "ref"],
    ["DELETE", "/agent-sessions/{sessionId}", "ref"],
  ];
  for (const [method, route, shape] of sessionRoutes) {
    const operation = contract.paths?.[route]?.[method.toLowerCase()];
    if (!operation) {
      issues.push(`missing ${method} ${route}`);
      continue;
    }
    const schema = operation.responses?.["200"]?.content?.["application/json"]?.schema
      ?? operation.responses?.["201"]?.content?.["application/json"]?.schema;
    if (shape === "array") {
      if (schema?.type !== "array" || schema?.items?.$ref !== "#/components/schemas/AgentSession") {
        issues.push(`${method} ${route} must return an array of AgentSession`);
      }
      continue;
    }
    if (schema?.$ref !== "#/components/schemas/AgentSession") {
      issues.push(`${method} ${route} must return AgentSession`);
    }
  }

  const agentPayloadRoutes = [
    ["GET", "/agent-sessions/{sessionId}/messages", "array", "#/components/schemas/AgentMessage"],
    ["POST", "/agent-sessions/{sessionId}/input", "array", "#/components/schemas/AgentMessage"],
    ["POST", "/agent-sessions/{sessionId}/tool-calls", "ref", "#/components/schemas/AgentToolCall"],
    ["POST", "/agent-sessions/{sessionId}/generated-files", "ref", "#/components/schemas/AgentGeneratedFile"],
    ["POST", "/agent-sessions/{sessionId}/approvals", "ref", "#/components/schemas/AgentApproval"],
    ["POST", "/agent-approvals/{approvalId}/resolve", "ref", "#/components/schemas/AgentApproval"],
    ["POST", "/agent-sessions/{sessionId}/interactive", "ref", "#/components/schemas/AgentInteractivePrompt"],
    ["POST", "/agent-interactive/{promptId}/answer", "ref", "#/components/schemas/AgentInteractivePrompt"],
  ];
  for (const [method, route, shape, ref] of agentPayloadRoutes) {
    const operation = contract.paths?.[route]?.[method.toLowerCase()];
    if (!operation) {
      issues.push(`missing ${method} ${route}`);
      continue;
    }
    const schema = operation.responses?.["200"]?.content?.["application/json"]?.schema
      ?? operation.responses?.["201"]?.content?.["application/json"]?.schema;
    if (shape === "array") {
      if (schema?.type !== "array" || schema?.items?.$ref !== ref) {
        issues.push(`${method} ${route} must return an array of ${schemaNameFromRef(ref)}`);
      }
      continue;
    }
    if (schema?.$ref !== ref) {
      issues.push(`${method} ${route} must return ${schemaNameFromRef(ref)}`);
    }
  }

  const requestBodyRoutes = [
    ["POST", "/workspaces/{workspaceId}/agent-sessions", "#/components/schemas/CreateAgentSessionRequest"],
    ["POST", "/agent-sessions/{sessionId}/input", "#/components/schemas/SendAgentInputRequest"],
    ["POST", "/agent-sessions/{sessionId}/tool-calls", "#/components/schemas/RecordAgentToolCallRequest"],
    ["POST", "/agent-sessions/{sessionId}/generated-files", "#/components/schemas/RecordAgentGeneratedFileRequest"],
    ["POST", "/agent-sessions/{sessionId}/cancel", "#/components/schemas/EmptyAgentActionRequest"],
    ["POST", "/agent-sessions/{sessionId}/resume", "#/components/schemas/EmptyAgentActionRequest"],
    ["POST", "/agent-sessions/{sessionId}/pin", "#/components/schemas/EmptyAgentActionRequest"],
    ["POST", "/agent-sessions/{sessionId}/unpin", "#/components/schemas/EmptyAgentActionRequest"],
    ["POST", "/agent-sessions/{sessionId}/hide", "#/components/schemas/EmptyAgentActionRequest"],
    ["POST", "/agent-sessions/{sessionId}/approvals", "#/components/schemas/CreateAgentApprovalRequest"],
    ["POST", "/agent-approvals/{approvalId}/resolve", "#/components/schemas/ResolveAgentApprovalRequest"],
    ["POST", "/agent-sessions/{sessionId}/interactive", "#/components/schemas/CreateAgentInteractiveRequest"],
    ["POST", "/agent-interactive/{promptId}/answer", "#/components/schemas/AnswerAgentInteractiveRequest"],
  ];
  for (const [method, route, ref] of requestBodyRoutes) {
    const schema = contract.paths?.[route]?.[method.toLowerCase()]
      ?.requestBody?.content?.["application/json"]?.schema;
    if (schema?.$ref !== ref) {
      issues.push(`${method} ${route} must accept ${schemaNameFromRef(ref)}`);
    }
  }

  const targetSchema = contract.components?.schemas?.AgentTarget;
  if (!targetSchema) {
    issues.push("missing AgentTarget schema");
    return issues;
  }
  for (const field of ["id", "provider", "target", "label", "status", "authStatus", "command"]) {
    if (!targetSchema.required?.includes(field)) {
      issues.push(`AgentTarget missing required field: ${field}`);
    }
    if (!Object.hasOwn(targetSchema.properties ?? {}, field)) {
      issues.push(`AgentTarget missing property: ${field}`);
    }
  }
  for (const field of ["statusReason", "commandPath", "detectedBy", "checkedBy"]) {
    if (!Object.hasOwn(targetSchema.properties ?? {}, field)) {
      issues.push(`AgentTarget missing property: ${field}`);
    }
  }
  const statusValues = targetSchema.properties?.status?.enum ?? [];
  for (const value of ["available", "setup_required"]) {
    if (!statusValues.includes(value)) {
      issues.push("AgentTarget status must enumerate available and setup_required");
      break;
    }
  }
  const detectionValues = targetSchema.properties?.detectedBy?.enum ?? [];
  for (const value of ["path", "builtin"]) {
    if (!detectionValues.includes(value)) {
      issues.push("AgentTarget detectedBy must enumerate detection sources");
      break;
    }
  }
  const authValues = targetSchema.properties?.authStatus?.enum ?? [];
  for (const value of ["unknown", "signed_in", "action_required"]) {
    if (!authValues.includes(value)) {
      issues.push("AgentTarget authStatus must enumerate readiness states");
      break;
    }
  }
  const checkedByValues = targetSchema.properties?.checkedBy?.enum ?? [];
  if (!checkedByValues.includes("provider")) {
    issues.push("AgentTarget checkedBy must enumerate readiness sources");
  }

  const sessionSchema = contract.components?.schemas?.AgentSession;
  if (!sessionSchema) {
    issues.push("missing AgentSession schema");
    return issues;
  }
  for (const field of ["id", "workspaceId", "provider", "target", "status", "pinned", "createdAt", "updatedAt"]) {
    if (!sessionSchema.required?.includes(field)) {
      issues.push(`AgentSession missing required field: ${field}`);
    }
    if (!Object.hasOwn(sessionSchema.properties ?? {}, field)) {
      issues.push(`AgentSession missing property: ${field}`);
    }
  }
  if (!Object.hasOwn(sessionSchema.properties ?? {}, "statusReason")) {
    issues.push("AgentSession missing property: statusReason");
  }
  const sessionStatusValues = sessionSchema.properties?.status?.enum ?? [];
  for (const value of ["active", "canceled", "failed", "waiting", "hidden", "deleted"]) {
    if (!sessionStatusValues.includes(value)) {
      if (value === "failed") {
        issues.push("AgentSession status must enumerate failed lifecycle state");
      } else if (value === "waiting") {
        issues.push("AgentSession status must enumerate waiting lifecycle state");
      } else {
        issues.push("AgentSession status must enumerate session lifecycle states");
      }
      break;
    }
  }

  const requestSchema = contract.paths?.["/agent-sessions/{sessionId}/requests"]?.get
    ?.responses?.["200"]?.content?.["application/json"]?.schema;
  if (requestSchema?.$ref !== "#/components/schemas/AgentRequests") {
    issues.push("GET /agent-sessions/{sessionId}/requests must return AgentRequests");
  }
  const agentRequestsSchema = contract.components?.schemas?.AgentRequests;
  if (!agentRequestsSchema) {
    issues.push("missing AgentRequests schema");
  } else {
    for (const field of ["approvals", "interactive"]) {
      if (!agentRequestsSchema.required?.includes(field)) {
        issues.push(`AgentRequests missing required field: ${field}`);
      }
      if (!Object.hasOwn(agentRequestsSchema.properties ?? {}, field)) {
        issues.push(`AgentRequests missing property: ${field}`);
      }
    }
    if (agentRequestsSchema.properties?.approvals?.items?.$ref !== "#/components/schemas/AgentApproval") {
      issues.push("AgentRequests approvals must contain AgentApproval");
    }
    if (agentRequestsSchema.properties?.interactive?.items?.$ref !== "#/components/schemas/AgentInteractivePrompt") {
      issues.push("AgentRequests interactive must contain AgentInteractivePrompt");
    }
  }
  const approvalSchema = contract.components?.schemas?.AgentApproval;
  if (!approvalSchema) {
    issues.push("missing AgentApproval schema");
  } else {
    for (const field of ["id", "sessionId", "messageId", "kind", "summary", "status", "createdAt"]) {
      if (!Object.hasOwn(approvalSchema.properties ?? {}, field)) {
        issues.push(`AgentApproval missing property: ${field}`);
      }
    }
    const approvalStatusValues = approvalSchema.properties?.status?.enum ?? [];
    for (const value of ["pending", "approved", "denied", "canceled"]) {
      if (!approvalStatusValues.includes(value)) {
        issues.push("AgentApproval status must enumerate request lifecycle states");
        break;
      }
    }
  }
  const interactiveSchema = contract.components?.schemas?.AgentInteractivePrompt;
  if (!interactiveSchema) {
    issues.push("missing AgentInteractivePrompt schema");
  } else {
    for (const field of ["id", "sessionId", "messageId", "question", "choices", "status", "createdAt"]) {
      if (!Object.hasOwn(interactiveSchema.properties ?? {}, field)) {
        issues.push(`AgentInteractivePrompt missing property: ${field}`);
      }
    }
    const interactiveStatusValues = interactiveSchema.properties?.status?.enum ?? [];
    for (const value of ["pending", "answered", "canceled"]) {
      if (!interactiveStatusValues.includes(value)) {
        issues.push("AgentInteractivePrompt status must enumerate request lifecycle states");
        break;
      }
    }
  }

  const messageSchema = contract.components?.schemas?.AgentMessage;
  if (!messageSchema) {
    issues.push("missing AgentMessage schema");
  } else {
    for (const field of ["id", "sessionId", "version", "role", "text"]) {
      if (!messageSchema.required?.includes(field)) {
        issues.push(`AgentMessage missing required field: ${field}`);
      }
      if (!Object.hasOwn(messageSchema.properties ?? {}, field)) {
        issues.push(`AgentMessage missing property: ${field}`);
      }
    }
    for (const field of ["toolCalls", "generatedFiles"]) {
      if (!Object.hasOwn(messageSchema.properties ?? {}, field)) {
        issues.push(`AgentMessage missing property: ${field}`);
      }
    }
    if (messageSchema.properties?.toolCalls?.items?.$ref !== "#/components/schemas/AgentToolCall") {
      issues.push("AgentMessage toolCalls must contain AgentToolCall");
    }
    if (messageSchema.properties?.generatedFiles?.items?.$ref !== "#/components/schemas/AgentGeneratedFile") {
      issues.push("AgentMessage generatedFiles must contain AgentGeneratedFile");
    }
  }

  const toolCallSchema = contract.components?.schemas?.AgentToolCall;
  if (!toolCallSchema) {
    issues.push("missing AgentToolCall schema");
  } else {
    for (const field of ["id", "sessionId", "messageId", "name", "status", "summary"]) {
      if (!Object.hasOwn(toolCallSchema.properties ?? {}, field)) {
        issues.push(`AgentToolCall missing property: ${field}`);
      }
    }
  }

  const generatedFileSchema = contract.components?.schemas?.AgentGeneratedFile;
  if (!generatedFileSchema) {
    issues.push("missing AgentGeneratedFile schema");
  } else {
    for (const field of ["id", "sessionId", "messageId", "path", "change", "summary"]) {
      if (!Object.hasOwn(generatedFileSchema.properties ?? {}, field)) {
        issues.push(`AgentGeneratedFile missing property: ${field}`);
      }
    }
  }

  const requestSchemas = [
    ["CreateAgentSessionRequest", ["provider", "target"]],
    ["SendAgentInputRequest", ["text"]],
    ["RecordAgentToolCallRequest", ["messageId", "name", "status", "summary"]],
    ["RecordAgentGeneratedFileRequest", ["messageId", "path", "change", "summary"]],
    ["CreateAgentApprovalRequest", ["kind", "summary"]],
    ["ResolveAgentApprovalRequest", ["status"]],
    ["CreateAgentInteractiveRequest", ["question", "choices"]],
    ["AnswerAgentInteractiveRequest", ["answer"]],
    ["EmptyAgentActionRequest", []],
  ];
  for (const [schemaName, fields] of requestSchemas) {
    const schema = contract.components?.schemas?.[schemaName];
    if (!schema) {
      issues.push(`missing ${schemaName} schema`);
      continue;
    }
    for (const field of fields) {
      if (!schema.required?.includes(field)) {
        issues.push(`${schemaName} missing required field: ${field}`);
      }
      if (!Object.hasOwn(schema.properties ?? {}, field)) {
        issues.push(`${schemaName} missing property: ${field}`);
      }
    }
  }

  return issues;
}

function schemaNameFromRef(ref) {
  return String(ref).split("/").at(-1);
}

export function verifyAppsOpenAPI(rootDir = ROOT) {
  const issues = [];
  const contractPath = path.join(rootDir, "contracts/openapi/apps.openapi.json");
  if (!fs.existsSync(contractPath)) {
    return ["apps OpenAPI file missing"];
  }

  let contract;
  try {
    contract = JSON.parse(fs.readFileSync(contractPath, "utf8"));
  } catch (error) {
    return [`apps OpenAPI is not valid JSON: ${error.message}`];
  }

  const expectedRoutes = [
    ["GET", "/workspaces/{workspaceId}/apps", "array", "#/components/schemas/AppInstallation"],
    ["POST", "/workspaces/{workspaceId}/apps", "ref", "#/components/schemas/AppInstallation"],
    ["POST", "/apps/{appId}/start", "ref", "#/components/schemas/AppInstallation"],
    ["POST", "/apps/{appId}/stop", "ref", "#/components/schemas/AppInstallation"],
    ["POST", "/apps/{appId}/restart", "ref", "#/components/schemas/AppInstallation"],
    ["DELETE", "/apps/{appId}", "ref", "#/components/schemas/AppInstallation"],
    ["GET", "/apps/{appId}/logs", "ref", "#/components/schemas/AppLogs"],
  ];
  for (const [method, route, shape, ref] of expectedRoutes) {
    const operation = contract.paths?.[route]?.[method.toLowerCase()];
    if (!operation) {
      issues.push(`missing ${method} ${route}`);
      continue;
    }
    const schema = operation.responses?.["200"]?.content?.["application/json"]?.schema
      ?? operation.responses?.["201"]?.content?.["application/json"]?.schema;
    if (shape === "array") {
      if (schema?.type !== "array" || schema?.items?.$ref !== ref) {
        issues.push(`${method} ${route} must return an array of ${ref}`);
      }
      continue;
    }
    if (schema?.$ref !== ref) {
      issues.push(`${method} ${route} must return ${ref}`);
    }
  }
  const installOperation = contract.paths?.["/workspaces/{workspaceId}/apps"]?.post;
  const installInputSchema = installOperation?.requestBody?.content?.["application/json"]?.schema;
  if (installInputSchema?.$ref !== "#/components/schemas/AppInstallInput") {
    issues.push("install route must accept AppInstallInput");
  }

  const installInput = contract.components?.schemas?.AppInstallInput;
  if (!installInput) {
    issues.push("missing AppInstallInput schema");
  } else {
    if (!installInput.required?.includes("packageDir")) {
      issues.push("AppInstallInput missing required field: packageDir");
    }
    if (!Object.hasOwn(installInput.properties ?? {}, "packageDir")) {
      issues.push("AppInstallInput missing property: packageDir");
    }
  }

  const installationSchema = contract.components?.schemas?.AppInstallation;
  if (!installationSchema) {
    issues.push("missing AppInstallation schema");
    return issues;
  }
  const installationRequired = ["id", "workspaceId", "packageDir", "manifest", "dataDir", "logDir", "runDir", "logs", "status", "createdAt", "updatedAt"];
  const installationProperties = [...installationRequired, "runtimeUrl"];
  for (const field of installationRequired) {
    if (!installationSchema.required?.includes(field)) {
      issues.push(`AppInstallation missing required field: ${field}`);
    }
  }
  for (const field of installationProperties) {
    if (!Object.hasOwn(installationSchema.properties ?? {}, field)) {
      issues.push(`AppInstallation missing property: ${field}`);
    }
  }
  const statusValues = installationSchema.properties?.status?.enum ?? [];
  for (const value of ["stopped", "running", "uninstalled"]) {
    if (!statusValues.includes(value)) {
      issues.push("AppInstallation status must enumerate stopped, running, and uninstalled");
      break;
    }
  }

  const manifestSchema = contract.components?.schemas?.AppManifest;
  if (!manifestSchema) {
    issues.push("missing AppManifest schema");
  } else {
    for (const field of ["schemaVersion", "appId", "version", "name", "runtime"]) {
      if (!manifestSchema.required?.includes(field)) {
        issues.push(`AppManifest missing required field: ${field}`);
      }
      if (!Object.hasOwn(manifestSchema.properties ?? {}, field)) {
        issues.push(`AppManifest missing property: ${field}`);
      }
    }
    if (!Object.hasOwn(manifestSchema.properties ?? {}, "permissions")) {
      issues.push("AppManifest missing property: permissions");
    }
    const permissionSchema = manifestSchema.properties?.permissions;
    const permissionValues = permissionSchema?.items?.enum ?? [];
    for (const value of ["storage.appData", "network.loopback"]) {
      if (!permissionValues.includes(value)) {
        issues.push("AppManifest permissions must enumerate supported app permissions");
        break;
      }
    }
  }

  const runtimeSchema = contract.components?.schemas?.AppRuntimeManifest;
  if (!runtimeSchema) {
    issues.push("missing AppRuntimeManifest schema");
  } else {
    for (const field of ["kind", "bootstrap", "healthcheckPath", "urlFile"]) {
      if (["kind", "bootstrap"].includes(field) && !runtimeSchema.required?.includes(field)) {
        issues.push(`AppRuntimeManifest missing required field: ${field}`);
      }
      if (!Object.hasOwn(runtimeSchema.properties ?? {}, field)) {
        issues.push(`AppRuntimeManifest missing property: ${field}`);
      }
    }
  }

  const logsSchema = contract.components?.schemas?.AppLogs;
  if (!logsSchema) {
    issues.push("missing AppLogs schema");
  } else {
    for (const field of ["appId", "stdout", "stderr", "stdoutPath", "stderrPath"]) {
      if (!logsSchema.required?.includes(field)) {
        issues.push(`AppLogs missing required field: ${field}`);
      }
      if (!Object.hasOwn(logsSchema.properties ?? {}, field)) {
        issues.push(`AppLogs missing property: ${field}`);
      }
    }
  }

  return issues;
}

export function verifyWorkbenchOpenAPI(rootDir = ROOT) {
  const issues = [];
  const contractPath = path.join(rootDir, "contracts/openapi/workbench.openapi.json");
  if (!fs.existsSync(contractPath)) {
    return ["workbench OpenAPI file missing"];
  }

  let contract;
  try {
    contract = JSON.parse(fs.readFileSync(contractPath, "utf8"));
  } catch (error) {
    return [`workbench OpenAPI is not valid JSON: ${error.message}`];
  }

  const route = contract.paths?.["/workspaces/{workspaceId}/workbench"];
  const getSchema = route?.get?.responses?.["200"]?.content?.["application/json"]?.schema;
  if (getSchema?.$ref !== "#/components/schemas/WorkbenchSnapshot") {
    issues.push("GET /workbench must return WorkbenchSnapshot");
  }
  const putRequestSchema = route?.put?.requestBody?.content?.["application/json"]?.schema;
  if (putRequestSchema?.$ref !== "#/components/schemas/WorkbenchSnapshot") {
    issues.push("PUT /workbench must accept WorkbenchSnapshot");
  }
  const putResponseSchema = route?.put?.responses?.["200"]?.content?.["application/json"]?.schema;
  if (putResponseSchema?.$ref !== "#/components/schemas/WorkbenchSnapshot") {
    issues.push("PUT /workbench must return WorkbenchSnapshot");
  }

  const snapshotSchema = contract.components?.schemas?.WorkbenchSnapshot;
  if (!snapshotSchema) {
    issues.push("missing WorkbenchSnapshot schema");
    return issues;
  }
  for (const field of ["workspaceId", "version", "nodes"]) {
    if (!snapshotSchema.required?.includes(field)) {
      issues.push(`WorkbenchSnapshot missing required field: ${field}`);
    }
    if (!Object.hasOwn(snapshotSchema.properties ?? {}, field)) {
      issues.push(`WorkbenchSnapshot missing property: ${field}`);
    }
  }
  for (const field of ["activeNode", "updatedAt"]) {
    if (!Object.hasOwn(snapshotSchema.properties ?? {}, field)) {
      issues.push(`WorkbenchSnapshot missing property: ${field}`);
    }
  }
  if (snapshotSchema.properties?.nodes?.items?.$ref !== "#/components/schemas/WorkbenchNode") {
    issues.push("WorkbenchSnapshot nodes must reference WorkbenchNode");
  }

  const nodeSchema = contract.components?.schemas?.WorkbenchNode;
  if (!nodeSchema) {
    issues.push("missing WorkbenchNode schema");
    return issues;
  }
  for (const field of ["id", "kind"]) {
    if (!nodeSchema.required?.includes(field)) {
      issues.push(`WorkbenchNode missing required field: ${field}`);
    }
    if (!Object.hasOwn(nodeSchema.properties ?? {}, field)) {
      issues.push(`WorkbenchNode missing property: ${field}`);
    }
  }
  for (const field of ["title", "state"]) {
    if (!Object.hasOwn(nodeSchema.properties ?? {}, field)) {
      issues.push(`WorkbenchNode missing property: ${field}`);
    }
  }
  const kindValues = nodeSchema.properties?.kind?.enum ?? [];
  for (const value of ["files", "terminal", "agent", "task", "browser", "app"]) {
    if (!kindValues.includes(value)) {
      issues.push("WorkbenchNode kind must enumerate supported node types");
      break;
    }
  }
  const stateSchema = nodeSchema.properties?.state;
  if (stateSchema?.type !== "object") {
    issues.push("WorkbenchNode state must be an object");
  }
  if (stateSchema?.additionalProperties?.type !== "string") {
    issues.push("WorkbenchNode state values must be strings");
  }
  if (stateSchema?.maxProperties !== 16) {
    issues.push("WorkbenchNode state must limit entries to 16");
  }

  return issues;
}

export function verifyArchitectureDocs(rootDir = ROOT) {
  const issues = [];
  for (const [file, requiredSnippets] of Object.entries(REQUIRED_ARCHITECTURE_DOC_SECTIONS)) {
    const fullPath = path.join(rootDir, file);
    if (!fs.existsSync(fullPath)) {
      issues.push(`required architecture document missing: ${file}`);
      continue;
    }

    const content = fs.readFileSync(fullPath, "utf8");
    for (const snippet of requiredSnippets) {
      if (!content.includes(snippet)) {
        issues.push(`${file} missing required section or term: ${snippet}`);
      }
    }
  }

  return issues;
}

export function verifyBoundaries(files = walk(ROOT)) {
  return files.filter((file) =>
    file.startsWith("desktop/src/renderer/") && file.includes("electron"),
  );
}

function main() {
  const rootDir = process.argv.slice(2).find((arg) => !arg.startsWith("--")) ?? ROOT;
  const violations = scanFiles(rootDir);
  const checkContracts = process.argv.includes("--contracts");
  const missingContracts = checkContracts ? verifyContracts(rootDir) : [];
  const eventContractIssues = checkContracts ? verifyEventContracts(rootDir) : [];
  const agentsContractIssues = checkContracts ? verifyAgentsOpenAPI(rootDir) : [];
  const appFactoryContractIssues = checkContracts ? verifyAppFactoryOpenAPI(rootDir) : [];
  const appsContractIssues = checkContracts ? verifyAppsOpenAPI(rootDir) : [];
  const workbenchContractIssues = checkContracts ? verifyWorkbenchOpenAPI(rootDir) : [];
  const architectureIssues = checkContracts ? verifyArchitectureDocs(rootDir) : [];
  const boundaryViolations = process.argv.includes("--boundaries") ? verifyBoundaries(walk(rootDir)) : [];
  const i18nIssues = process.argv.includes("--i18n") ? verifyI18n(rootDir) : [];

  if (violations.length > 0 || missingContracts.length > 0 || eventContractIssues.length > 0 || agentsContractIssues.length > 0 || appFactoryContractIssues.length > 0 || appsContractIssues.length > 0 || workbenchContractIssues.length > 0 || architectureIssues.length > 0 || boundaryViolations.length > 0 || i18nIssues.length > 0) {
    for (const file of violations) {
      console.error(`blocked term found in ${file}`);
    }
    for (const file of missingContracts) {
      console.error(`required contract file missing: ${file}`);
    }
    for (const issue of eventContractIssues) {
      console.error(`event contract issue: ${issue}`);
    }
    for (const issue of agentsContractIssues) {
      console.error(`agents contract issue: ${issue}`);
    }
    for (const issue of appFactoryContractIssues) {
      console.error(`app factory contract issue: ${issue}`);
    }
    for (const issue of appsContractIssues) {
      console.error(`apps contract issue: ${issue}`);
    }
    for (const issue of workbenchContractIssues) {
      console.error(`workbench contract issue: ${issue}`);
    }
    for (const issue of architectureIssues) {
      console.error(`architecture document issue: ${issue}`);
    }
    for (const file of boundaryViolations) {
      console.error(`renderer boundary violation: ${file}`);
    }
    for (const issue of i18nIssues) {
      console.error(`i18n issue: ${issue}`);
    }
    process.exitCode = 1;
    return;
  }

  console.log("policy check passed");
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  main();
}
