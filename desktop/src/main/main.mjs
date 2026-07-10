import { app, BrowserWindow, clipboard, dialog, ipcMain, Menu, shell } from "electron";
import { spawn } from "node:child_process";
import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { buildDaemonLaunchConfig, createRunToken } from "./daemonSupervisor.mjs";

const currentFile = fileURLToPath(import.meta.url);
const mainDir = path.dirname(currentFile);
const appRoot = path.resolve(mainDir, "../../");
const repoRoot = path.resolve(appRoot, "../");

let daemonProcess = null;
let backendConfigPromise = null;
let daemonStatus = { state: "idle", message: "", code: null, signal: "" };
let mainWindow = null;
let lastBackendConfig = null;
const daemonLogLines = [];
const maxDaemonLogLines = 500;

app.whenReady().then(async () => {
  registerIpc();
  installAppMenu();
  mainWindow = await createMainWindow();
  scheduleSmokeQuit();

  app.on("activate", async () => {
    if (BrowserWindow.getAllWindows().length === 0) {
      mainWindow = await createMainWindow();
      scheduleSmokeQuit();
    }
  });
});

app.on("window-all-closed", () => {
  if (process.platform !== "darwin") {
    app.quit();
  }
});

app.on("before-quit", () => {
  stopDaemon();
});

function registerIpc() {
  ipcMain.handle("mavry:getBackendConfig", async () => {
    return ensureBackendConfig();
  });
  ipcMain.handle("mavry:getDaemonStatus", async () => {
    return daemonStatus;
  });
  ipcMain.handle("mavry:getDiagnostics", async () => {
    return diagnosticsSnapshot();
  });
  ipcMain.handle("mavry:exportDiagnostics", async () => {
    return exportDiagnostics();
  });
  ipcMain.handle("mavry:openUserData", async () => {
    await shell.openPath(app.getPath("userData"));
    return { path: app.getPath("userData") };
  });
  ipcMain.handle("mavry:copyText", async (_event, text) => {
    clipboard.writeText(String(text ?? ""));
    return { copied: true };
  });
  ipcMain.handle("mavry:openPath", async (_event, targetPath) => {
    const normalized = String(targetPath ?? "").trim();
    if (!normalized) {
      return { opened: false, path: "" };
    }
    await shell.openPath(normalized);
    return { opened: true, path: normalized };
  });
  ipcMain.handle("mavry:chooseWorkspaceRoot", async () => {
    const result = await dialog.showOpenDialog(mainWindow ?? undefined, {
      title: "Choose workspace folder",
      properties: ["openDirectory", "createDirectory"],
    });
    return result.canceled ? "" : result.filePaths[0] ?? "";
  });
  ipcMain.handle("mavry:chooseAppPackage", async () => {
    const result = await dialog.showOpenDialog(mainWindow ?? undefined, {
      title: "Choose app package folder",
      properties: ["openDirectory"],
    });
    return result.canceled ? "" : result.filePaths[0] ?? "";
  });
}

async function createMainWindow() {
  const window = new BrowserWindow({
    width: 1440,
    height: 960,
    minWidth: 960,
    minHeight: 680,
    title: "Mavry",
    backgroundColor: "#f6f7f9",
    webPreferences: {
      preload: path.join(appRoot, "src/preload/preload.mjs"),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: false,
    },
  });

  window.on("closed", () => {
    if (mainWindow === window) {
      mainWindow = null;
    }
  });
  installWindowGuards(window);

  await window.loadFile(path.join(appRoot, "src/renderer/index.html"));
  return window;
}

async function ensureBackendConfig() {
  if (!backendConfigPromise) {
    backendConfigPromise = startDaemon();
  }
  return backendConfigPromise;
}

async function startDaemon() {
  setDaemonStatus({ state: "starting", message: "Starting local service", code: null, signal: "" });
  const token = createRunToken();
  const runDir = path.join(app.getPath("userData"), "run");
  const listenerInfoPath = path.join(runDir, "listener.json");
  const dbPath = path.join(app.getPath("userData"), "mavry.db");
  await fs.mkdir(runDir, { recursive: true });
  await removeIfExists(listenerInfoPath);

  const daemonPath = resolveDaemonPath();
  const launch = buildDaemonLaunchConfig({ daemonPath, listenerInfoPath, token });
  const spawnOptions = spawnOptionsFor(launch, dbPath);
  daemonProcess = spawn(spawnOptions.command, spawnOptions.args, {
    cwd: repoRoot,
    env: spawnOptions.env,
    stdio: ["ignore", "pipe", "pipe"],
    windowsHide: true,
  });

  daemonProcess.stdout?.on("data", (chunk) => recordDaemonOutput("stdout", chunk));
  daemonProcess.stderr?.on("data", (chunk) => recordDaemonOutput("stderr", chunk));
  daemonProcess.once("exit", (code, signal) => {
    daemonProcess = null;
    backendConfigPromise = null;
    if (code !== 0 && signal !== "SIGTERM") {
      const message = `Local service exited with code ${code ?? ""} ${signal ?? ""}`.trim();
      setDaemonStatus({ state: "exited", message, code, signal: signal ?? "" });
      console.error(message);
      return;
    }
    setDaemonStatus({ state: "stopped", message: "Local service stopped", code, signal: signal ?? "" });
  });

  const config = await waitForListenerInfo(listenerInfoPath, daemonProcess);
  lastBackendConfig = config;
  setDaemonStatus({ state: "running", message: "Local service running", code: null, signal: "" });
  return config;
}

function spawnOptionsFor(launch, dbPath) {
  const env = {
    ...process.env,
    ...launch.env,
    MAVRYD_DB_PATH: dbPath,
  };
  if (launch.command.endsWith(".go")) {
    return {
      command: "go",
      args: ["run", launch.command],
      env,
    };
  }
  return {
    command: launch.command,
    args: launch.args ?? [],
    env,
  };
}

function resolveDaemonPath() {
  const packagedPath = path.join(process.resourcesPath ?? "", "bin", process.platform === "win32" ? "mavryd.exe" : "mavryd");
  if (app.isPackaged) {
    return packagedPath;
  }
  return path.join(repoRoot, "daemon/cmd/mavryd/main.go");
}

async function waitForListenerInfo(listenerInfoPath, child) {
  const deadline = Date.now() + 15000;
  let lastError = null;
  while (Date.now() < deadline) {
    if (child.exitCode !== null) {
      throw new Error(`mavryd exited before startup with code ${child.exitCode}`);
    }
    try {
      const content = await fs.readFile(listenerInfoPath, "utf8");
      const info = JSON.parse(content);
      if (info.endpoint && info.token) {
        return { endpoint: info.endpoint, token: info.token };
      }
      lastError = new Error("listener info was incomplete");
    } catch (error) {
      lastError = error;
    }
    await delay(100);
  }
  throw new Error(`mavryd startup timed out: ${lastError?.message ?? "listener info missing"}`);
}

function installWindowGuards(window) {
  window.webContents.setWindowOpenHandler(({ url }) => {
    if (isAllowedShellOrRuntimeUrl(url)) {
      return { action: "allow" };
    }
    void shell.openExternal(url).catch(() => {});
    return { action: "deny" };
  });
  window.webContents.on("will-navigate", (event, url) => {
    if (!isAllowedShellOrRuntimeUrl(url)) {
      event.preventDefault();
    }
  });
  window.webContents.session.on("will-download", (event) => {
    event.preventDefault();
  });
  window.webContents.session.setPermissionRequestHandler((_webContents, _permission, callback) => {
    callback(false);
  });
}

function installAppMenu() {
  const template = [
    {
      label: "File",
      submenu: [
        menuItem("New Workspace", "new-workspace"),
        menuItem("Open Files", "open-files"),
        menuItem("Open Terminal", "open-terminal"),
        { type: "separator" },
        menuItem("Export Diagnostics", "export-diagnostics"),
        menuItem("Open Data Folder", "open-user-data"),
        { type: "separator" },
        { role: process.platform === "darwin" ? "close" : "quit" },
      ],
    },
    {
      label: "Edit",
      submenu: [
        { role: "undo" },
        { role: "redo" },
        { type: "separator" },
        { role: "cut" },
        { role: "copy" },
        { role: "paste" },
        { role: "selectAll" },
      ],
    },
    {
      label: "View",
      submenu: [
        { role: "reload" },
        { role: "toggleDevTools" },
        { type: "separator" },
        { role: "resetZoom" },
        { role: "zoomIn" },
        { role: "zoomOut" },
        { type: "separator" },
        { role: "togglefullscreen" },
      ],
    },
  ];
  Menu.setApplicationMenu(Menu.buildFromTemplate(template));
}

function menuItem(label, command) {
  return {
    label,
    click() {
      sendHostCommand(command);
    },
  };
}

function sendHostCommand(command) {
  const target = BrowserWindow.getFocusedWindow() ?? mainWindow;
  target?.webContents.send("mavry:hostCommand", { command });
}

function scheduleSmokeQuit() {
  const timeoutMs = Number(process.env.MAVRY_DESKTOP_SMOKE_TIMEOUT_MS ?? 0);
  if (!Number.isFinite(timeoutMs) || timeoutMs <= 0) {
    return;
  }
  setTimeout(() => {
    app.quit();
  }, timeoutMs).unref?.();
}

function isAllowedShellOrRuntimeUrl(value) {
  let parsed;
  try {
    parsed = new URL(value);
  } catch {
    return false;
  }
  if (parsed.protocol === "file:") {
    return path.normalize(fileURLToPath(parsed)).startsWith(appRoot);
  }
  return ["http:", "https:"].includes(parsed.protocol) && isLoopbackHost(parsed.hostname);
}

function isLoopbackHost(hostname) {
  const normalized = String(hostname ?? "").toLowerCase();
  return normalized === "localhost" || normalized === "127.0.0.1" || normalized === "::1";
}

function stopDaemon() {
  if (!daemonProcess) {
    return;
  }
  const child = daemonProcess;
  daemonProcess = null;
  setDaemonStatus({ state: "stopping", message: "Stopping local service", code: null, signal: "" });
  child.kill();
}

function setDaemonStatus(status) {
  daemonStatus = { ...daemonStatus, ...status };
  for (const window of BrowserWindow.getAllWindows()) {
    window.webContents.send("mavry:daemonStatus", daemonStatus);
  }
}

function recordDaemonOutput(stream, chunk) {
  const text = chunk.toString();
  for (const line of text.split(/\r?\n/)) {
    if (!line) {
      continue;
    }
    daemonLogLines.push({
      time: new Date().toISOString(),
      stream,
      message: line,
    });
  }
  if (daemonLogLines.length > maxDaemonLogLines) {
    daemonLogLines.splice(0, daemonLogLines.length - maxDaemonLogLines);
  }
  const output = text.trimEnd();
  if (!output) {
    return;
  }
  if (stream === "stderr") {
    console.error(`[mavryd] ${output}`);
  } else {
    console.info(`[mavryd] ${output}`);
  }
}

async function diagnosticsSnapshot() {
  const userData = app.getPath("userData");
  const runDir = path.join(userData, "run");
  const listenerInfoPath = path.join(runDir, "listener.json");
  const dbPath = path.join(userData, "mavry.db");
  const release = await releaseSnapshot();
  return {
    generatedAt: new Date().toISOString(),
    app: {
      name: app.getName(),
      version: app.getVersion(),
      packaged: app.isPackaged,
      locale: app.getLocale(),
    },
    runtime: {
      platform: process.platform,
      arch: process.arch,
      versions: {
        electron: process.versions.electron,
        chrome: process.versions.chrome,
        node: process.versions.node,
        v8: process.versions.v8,
      },
    },
    paths: {
      appRoot,
      repoRoot,
      userData,
      runDir,
      listenerInfoPath,
      dbPath,
      bundleDir: release.paths.bundleDir,
      releaseDir: release.paths.releaseDir,
      updateManifestPath: release.paths.updateManifestPath,
    },
    release,
    daemon: {
      status: daemonStatus,
      pid: daemonProcess?.pid ?? null,
      endpoint: lastBackendConfig?.endpoint ?? "",
      recentOutput: daemonLogLines.slice(-maxDaemonLogLines),
    },
    windows: BrowserWindow.getAllWindows().map((window) => ({
      id: window.id,
      title: window.getTitle(),
      bounds: window.getBounds(),
      focused: window.isFocused(),
      visible: window.isVisible(),
    })),
  };
}

async function releaseSnapshot() {
  const bundleDir = path.join(appRoot, "dist", "desktop-bundle");
  const releaseDir = path.join(appRoot, "dist", "release");
  const bundleManifestPath = path.join(bundleDir, "bundle-manifest.json");
  const updateManifestPath = path.join(releaseDir, "update-manifest.json");
  const bundleManifest = await readOptionalJson(bundleManifestPath);
  const updateManifest = await readOptionalJson(updateManifestPath);
  const archivePath = updateManifest?.archive ? path.join(releaseDir, updateManifest.archive) : "";
  const archiveStat = archivePath ? await statOptional(archivePath) : null;
  return {
    paths: {
      bundleDir,
      releaseDir,
      bundleManifestPath,
      updateManifestPath,
      archivePath,
    },
    bundle: bundleManifest ? {
      generatedAt: bundleManifest.generatedAt ?? "",
      platform: bundleManifest.platform ?? "",
      arch: bundleManifest.arch ?? "",
      fileCount: Number(bundleManifest.fileCount ?? 0),
      daemonBundled: Boolean(bundleManifest.daemon?.bundled),
      daemonPath: bundleManifest.daemon?.destination ?? "",
    } : null,
    update: updateManifest ? {
      generatedAt: updateManifest.generatedAt ?? "",
      name: updateManifest.name ?? "",
      version: updateManifest.version ?? "",
      platform: updateManifest.platform ?? "",
      arch: updateManifest.arch ?? "",
      archive: updateManifest.archive ?? "",
      size: Number(updateManifest.size ?? 0),
      archiveExists: Boolean(archiveStat?.isFile()),
      archiveSize: archiveStat?.size ?? 0,
      sizeMatches: Boolean(archiveStat?.isFile()) && Number(updateManifest.size ?? 0) === archiveStat.size,
      sha256: updateManifest.checksum?.sha256 ?? "",
      channel: updateManifest.update?.channel ?? "",
      strategy: updateManifest.update?.strategy ?? "",
    } : null,
  };
}

async function exportDiagnostics() {
  const snapshot = await diagnosticsSnapshot();
  const exportDir = path.join(app.getPath("userData"), "diagnostics");
  await fs.mkdir(exportDir, { recursive: true });
  const fileName = `mavry-diagnostics-${fileStamp(new Date())}.json`;
  const exportPath = path.join(exportDir, fileName);
  await fs.writeFile(exportPath, `${JSON.stringify(snapshot, null, 2)}\n`, "utf8");
  await shell.showItemInFolder(exportPath);
  return { path: exportPath, diagnostics: snapshot };
}

function fileStamp(date) {
  return date.toISOString().replaceAll(":", "-").replaceAll(".", "-");
}

async function removeIfExists(targetPath) {
  try {
    await fs.rm(targetPath, { force: true });
  } catch {
  }
}

async function readOptionalJson(targetPath) {
  try {
    return JSON.parse(await fs.readFile(targetPath, "utf8"));
  } catch {
    return null;
  }
}

async function statOptional(targetPath) {
  try {
    return await fs.stat(targetPath);
  } catch {
    return null;
  }
}

function delay(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
