import fs from "node:fs/promises";
import path from "node:path";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";

const currentFile = fileURLToPath(import.meta.url);
const scriptsDir = path.dirname(currentFile);
const desktopRoot = path.resolve(scriptsDir, "..");
const repoRoot = path.resolve(desktopRoot, "..");
const outDir = path.join(desktopRoot, "dist", "desktop-bundle");

const requiredFiles = [
  "package.json",
  "src/main/daemonSupervisor.mjs",
  "src/main/main.mjs",
  "src/preload/backendConfig.mjs",
  "src/preload/preload.mjs",
  "src/renderer/index.html",
  "src/renderer/styles.css",
  "src/renderer/app.mjs",
];

await fs.rm(outDir, { recursive: true, force: true });
await fs.mkdir(outDir, { recursive: true });

for (const relativePath of requiredFiles) {
  await copyFile(relativePath);
}
await copyDirectory("src/renderer/src", path.join(outDir, "src/renderer/src"));

const daemon = await locateDaemonBinary();
const fileList = await listBundleFiles(outDir);
await verifyBundle({ daemon, fileList });
const manifest = {
  generatedAt: new Date().toISOString(),
  platform: process.platform,
  arch: process.arch,
  entry: "src/main/main.mjs",
  renderer: "src/renderer/index.html",
  fileCount: fileList.length,
  files: fileList,
  daemon,
};

await fs.writeFile(path.join(outDir, "bundle-manifest.json"), `${JSON.stringify(manifest, null, 2)}\n`, "utf8");
console.log(`Desktop bundle staged at ${outDir}`);

async function copyFile(relativePath) {
  const source = path.join(desktopRoot, relativePath);
  const destination = path.join(outDir, relativePath);
  await fs.mkdir(path.dirname(destination), { recursive: true });
  await fs.copyFile(source, destination);
}

async function copyDirectory(sourceDir, destinationDir) {
  await fs.mkdir(destinationDir, { recursive: true });
  for (const entry of await fs.readdir(path.join(desktopRoot, sourceDir), { withFileTypes: true })) {
    const source = path.join(sourceDir, entry.name);
    const destination = path.join(destinationDir, entry.name);
    if (entry.isDirectory()) {
      await copyDirectory(source, destination);
    } else if (entry.isFile() && !entry.name.endsWith(".test.mjs")) {
      await fs.mkdir(path.dirname(destination), { recursive: true });
      await fs.copyFile(path.join(desktopRoot, source), destination);
    }
  }
}

async function locateDaemonBinary() {
  const candidates = daemonCandidates();
  const destination = path.join(outDir, "bin", daemonBinaryName());
  for (const candidate of candidates) {
    try {
      const stat = await fs.stat(candidate);
      if (stat.isFile()) {
        await fs.mkdir(path.dirname(destination), { recursive: true });
        await fs.copyFile(candidate, destination);
        return { bundled: true, source: candidate, destination };
      }
    } catch {
    }
  }
  await buildDaemonBinary(destination);
  return {
    bundled: true,
    source: path.join(repoRoot, "daemon/cmd/mavryd/main.go"),
    destination,
    built: true,
  };
}

async function listBundleFiles(rootDir, currentDir = rootDir) {
  const files = [];
  for (const entry of await fs.readdir(currentDir, { withFileTypes: true })) {
    const fullPath = path.join(currentDir, entry.name);
    if (entry.isDirectory()) {
      files.push(...await listBundleFiles(rootDir, fullPath));
    } else if (entry.isFile()) {
      files.push(toPosixPath(path.relative(rootDir, fullPath)));
    }
  }
  return files.sort();
}

async function verifyBundle({ daemon, fileList }) {
  for (const relativePath of requiredFiles) {
    if (!fileList.includes(toPosixPath(relativePath))) {
      throw new Error(`bundle is missing ${relativePath}`);
    }
  }
  if (!fileList.includes("src/renderer/src/features/workspace/workspaceScreenController.mjs")) {
    throw new Error("bundle is missing workspace screen controller");
  }
  if (!daemon?.bundled || !daemon.destination) {
    throw new Error("bundle is missing local service binary");
  }
  const daemonStat = await fs.stat(daemon.destination);
  if (!daemonStat.isFile() || daemonStat.size <= 0) {
    throw new Error("local service binary is empty");
  }
}

function toPosixPath(value) {
  return String(value ?? "").replaceAll(path.sep, "/");
}

function daemonCandidates() {
  const name = daemonBinaryName();
  return [
    path.join(repoRoot, "daemon", "bin", name),
    path.join(repoRoot, "bin", name),
    path.join(desktopRoot, "bin", name),
  ];
}

function daemonBinaryName() {
  return process.platform === "win32" ? "mavryd.exe" : "mavryd";
}

async function buildDaemonBinary(destination) {
  await fs.mkdir(path.dirname(destination), { recursive: true });
  await run("go", ["build", "-o", destination, "./daemon/cmd/mavryd"], repoRoot);
}

function run(command, args, cwd) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, { cwd, stdio: "inherit", windowsHide: true });
    child.once("error", reject);
    child.once("exit", (code) => {
      if (code === 0) {
        resolve();
        return;
      }
      reject(new Error(`${command} exited with code ${code}`));
    });
  });
}
