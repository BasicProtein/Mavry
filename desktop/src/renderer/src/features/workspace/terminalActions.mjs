export function createTerminalActions({ store, writeJson }) {
  return {
    async createTerminal(workspaceId, input = {}) {
      const session = await writeJson({
        path: `/workspaces/${encodeSegment(workspaceId)}/terminals`,
        method: "POST",
        body: {
          cwd: input.cwd,
          columns: input.columns,
          rows: input.rows,
        },
      });
      store.setTerminalSession(session);
      return session;
    },
    async sendInput(sessionId, data) {
      return writeJson({
        path: `/terminals/${encodeSegment(sessionId)}/input`,
        method: "POST",
        body: { data },
      });
    },
    async appendOutput(sessionId, data) {
      return writeJson({
        path: `/terminals/${encodeSegment(sessionId)}/output`,
        method: "POST",
        body: { data },
      });
    },
    async resizeTerminal(sessionId, input) {
      const session = await writeJson({
        path: `/terminals/${encodeSegment(sessionId)}/resize`,
        method: "POST",
        body: { columns: input.columns, rows: input.rows },
      });
      store.setTerminalSession(session);
      return session;
    },
    async closeTerminal(sessionId) {
      const session = await writeJson({
        path: `/terminals/${encodeSegment(sessionId)}/close`,
        method: "POST",
        body: {},
      });
      store.setTerminalSession(session);
      return session;
    },
  };
}

function encodeSegment(value) {
  return encodeURIComponent(value);
}
