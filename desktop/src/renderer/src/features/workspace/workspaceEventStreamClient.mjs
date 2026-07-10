export function createWorkspaceEventStreamClient({ endpoint, token, WebSocketImpl = globalThis.WebSocket, handleFrame, onError = () => {}, onStatusChange = () => {} }) {
  return {
    connect(options = {}) {
      const socket = new WebSocketImpl(eventStreamUrl(endpoint, token));
      onStatusChange("connecting");
      socket.onopen = () => {
        socket.send(JSON.stringify(subscribeFrame(options)));
      };
      socket.onmessage = async (message) => {
        try {
          await handleFrame(JSON.parse(message.data));
        } catch {
          onError(new Error("event stream frame was not valid JSON"));
        }
      };
      socket.onerror = (error) => {
        onStatusChange("error");
        onError(error instanceof Error ? error : new Error("event stream socket error"));
      };
      socket.onclose = () => {
        onStatusChange("closed");
      };
      return {
        socket,
        close() {
          socket.close();
        },
      };
    },
  };
}

function eventStreamUrl(endpoint, token) {
  const url = new URL(endpoint);
  url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
  url.pathname = "/events/ws";
  url.search = `?token=${encodeURIComponent(token)}`;
  return url.toString();
}

function subscribeFrame(options) {
  const frame = { type: "subscribe" };
  if (options.topics) {
    frame.topics = [...options.topics];
  }
  if (options.afterCursor !== undefined) {
    frame.afterCursor = options.afterCursor;
  }
  return frame;
}
