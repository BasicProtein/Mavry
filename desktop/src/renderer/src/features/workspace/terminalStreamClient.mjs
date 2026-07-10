export function createTerminalStreamClient({
  endpoint,
  token,
  store,
  WebSocketImpl = globalThis.WebSocket,
  onError = () => {},
  onFrame = () => {},
  onStatusChange = () => {},
}) {
  return {
    connect(sessionId) {
      const socket = new WebSocketImpl(terminalStreamUrl(endpoint, token, sessionId));
      onStatusChange("connecting");

      socket.onmessage = async (message) => {
        let frame;
        try {
          frame = JSON.parse(message.data);
        } catch {
          onError(new Error("terminal stream frame was not valid JSON"));
          return;
        }

        handleFrame({ frame, sessionId, store, onError });
        onFrame(frame);
      };
      socket.onerror = (error) => {
        onStatusChange("error");
        onError(error instanceof Error ? error : new Error("terminal stream socket error"));
      };
      socket.onclose = () => {
        onStatusChange("closed");
      };

      return {
        socket,
        sendInput(data) {
          socket.send(JSON.stringify({ type: "input", data }));
        },
        resize({ columns, rows }) {
          socket.send(JSON.stringify({ type: "resize", columns, rows }));
        },
        requestSnapshot() {
          socket.send(JSON.stringify({ type: "snapshot" }));
        },
        closeTerminal() {
          socket.send(JSON.stringify({ type: "close" }));
        },
        close() {
          socket.close();
        },
      };
    },
  };
}

function terminalStreamUrl(endpoint, token, sessionId) {
  const url = new URL(endpoint);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  url.pathname = `/terminals/${encodeURIComponent(sessionId)}/stream`;
  url.search = `?token=${encodeURIComponent(token)}`;
  return url.toString();
}

function handleFrame({ frame, sessionId, store, onError }) {
  if (frame.type === "error") {
    onError(new Error(frame.message || "terminal stream error"));
    return;
  }

  switch (frame.type) {
    case "snapshot":
      store.setTerminalSession(snapshotSession(frame, sessionId));
      return;
    case "input":
    case "output":
      store.setTerminalSession(appendTranscriptFrame(store, frame, sessionId));
      return;
    case "resize":
    case "exit":
      store.setTerminalSession(updateSessionState(store, frame, sessionId));
      return;
    default:
      return;
  }
}

function snapshotSession(frame, fallbackSessionId) {
  return {
    id: frame.sessionId ?? fallbackSessionId,
    status: frame.status,
    columns: frame.columns,
    rows: frame.rows,
    output: frame.output ?? "",
    transcript: cloneTranscript(frame.transcript ?? []),
  };
}

function appendTranscriptFrame(store, frame, fallbackSessionId) {
  const sessionId = frame.sessionId ?? fallbackSessionId;
  const current = currentTerminalSession(store, sessionId);
  const nextTranscript = mergeTranscript(current.transcript ?? [], {
    sessionId,
    sequence: frame.sequence,
    direction: frame.direction ?? frame.type,
    data: frame.data ?? "",
  });

  return {
    ...current,
    id: sessionId,
    output: shouldAppendToOutput(frame) ? `${current.output ?? ""}${frame.data ?? ""}` : (current.output ?? ""),
    transcript: nextTranscript,
  };
}

function shouldAppendToOutput(frame) {
  return frame.type === "output";
}

function updateSessionState(store, frame, fallbackSessionId) {
  const sessionId = frame.sessionId ?? fallbackSessionId;
  const current = currentTerminalSession(store, sessionId);
  return {
    ...current,
    id: sessionId,
    status: frame.status ?? current.status,
    columns: frame.columns ?? current.columns,
    rows: frame.rows ?? current.rows,
    transcript: cloneTranscript(current.transcript ?? []),
  };
}

function currentTerminalSession(store, sessionId) {
  return store.getState().terminalSessions[sessionId] ?? {
    id: sessionId,
    status: "running",
    output: "",
    transcript: [],
  };
}

function mergeTranscript(existing, entry) {
  const bySequence = new Map();
  for (const item of existing) {
    bySequence.set(item.sequence, { ...item });
  }
  bySequence.set(entry.sequence, { ...entry });
  return [...bySequence.values()].sort((left, right) => left.sequence - right.sequence);
}

function cloneTranscript(transcript) {
  return transcript.map((entry) => ({ ...entry }));
}
