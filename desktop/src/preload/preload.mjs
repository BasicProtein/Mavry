import { contextBridge, ipcRenderer } from "electron";

contextBridge.exposeInMainWorld("mavryHost", {
  runtime: {
    getBackendConfig() {
      return ipcRenderer.invoke("mavry:getBackendConfig");
    },
    getDaemonStatus() {
      return ipcRenderer.invoke("mavry:getDaemonStatus");
    },
    getDiagnostics() {
      return ipcRenderer.invoke("mavry:getDiagnostics");
    },
    exportDiagnostics() {
      return ipcRenderer.invoke("mavry:exportDiagnostics");
    },
    openUserData() {
      return ipcRenderer.invoke("mavry:openUserData");
    },
    copyText(text) {
      return ipcRenderer.invoke("mavry:copyText", text);
    },
    openPath(path) {
      return ipcRenderer.invoke("mavry:openPath", path);
    },
    onHostCommand(callback) {
      const listener = (_event, command) => callback(command);
      ipcRenderer.on("mavry:hostCommand", listener);
      return () => ipcRenderer.removeListener("mavry:hostCommand", listener);
    },
    onDaemonStatus(callback) {
      const listener = (_event, status) => callback(status);
      ipcRenderer.on("mavry:daemonStatus", listener);
      return () => ipcRenderer.removeListener("mavry:daemonStatus", listener);
    },
  },
  files: {
    chooseWorkspaceRoot() {
      return ipcRenderer.invoke("mavry:chooseWorkspaceRoot");
    },
    chooseAppPackage() {
      return ipcRenderer.invoke("mavry:chooseAppPackage");
    },
  },
});
