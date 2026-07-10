export function createBackendConfig(listenerInfo) {
  return {
    endpoint: listenerInfo.endpoint,
    token: listenerInfo.token,
  };
}
