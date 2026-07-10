import fs from "node:fs/promises";
import path from "node:path";
import { createHash } from "node:crypto";
import { fileURLToPath } from "node:url";

const currentFile = fileURLToPath(import.meta.url);
const desktopRoot = path.resolve(path.dirname(currentFile), "..");
const distRoot = path.join(desktopRoot, "dist");
const bundleDir = path.join(distRoot, "desktop-bundle");
const releaseDir = path.join(distRoot, "release");

const bundleManifestPath = path.join(bundleDir, "bundle-manifest.json");
const updateManifestPath = path.join(releaseDir, "update-manifest.json");

const bundleManifest = await readJson(bundleManifestPath, "bundle manifest is missing");
const updateManifest = await readJson(updateManifestPath, "update manifest is missing");

const archivePath = path.join(releaseDir, requiredString(updateManifest.archive, "update manifest archive is required"));
const archiveStat = await fs.stat(archivePath);
if (!archiveStat.isFile()) {
  throw new Error("release archive is not a file");
}

if (Number(updateManifest.size) !== archiveStat.size) {
  throw new Error(`release archive size mismatch: manifest ${updateManifest.size}, actual ${archiveStat.size}`);
}

const expectedSha256 = updateManifest.checksum?.sha256 ?? "";
if (expectedSha256) {
  const actualSha256 = await sha256File(archivePath);
  if (expectedSha256 !== actualSha256) {
    throw new Error("release archive checksum mismatch");
  }
}

if (!bundleManifest.daemon?.bundled) {
  throw new Error("desktop bundle does not include the local service binary");
}

const daemonPath = bundleManifest.daemon?.destination ?? path.join(bundleDir, "bin", daemonBinaryName());
const daemonStat = await fs.stat(daemonPath);
if (!daemonStat.isFile() || daemonStat.size <= 0) {
  throw new Error("local service binary is missing or empty");
}

const requiredBundleFiles = [
  "package.json",
  "src/main/main.mjs",
  "src/preload/preload.mjs",
  "src/renderer/index.html",
  "src/renderer/app.mjs",
  "src/renderer/src/features/workspace/workspaceScreenController.mjs",
];
const files = new Set(bundleManifest.files ?? []);
for (const relativePath of requiredBundleFiles) {
  if (!files.has(relativePath)) {
    throw new Error(`desktop bundle is missing ${relativePath}`);
  }
}

console.log(`Release verified: ${archivePath}`);

async function readJson(targetPath, missingMessage) {
  try {
    return JSON.parse(await fs.readFile(targetPath, "utf8"));
  } catch (error) {
    if (error?.code === "ENOENT") {
      throw new Error(missingMessage);
    }
    throw error;
  }
}

function requiredString(value, message) {
  const normalized = String(value ?? "").trim();
  if (!normalized) {
    throw new Error(message);
  }
  return normalized;
}

async function sha256File(targetPath) {
  const content = await fs.readFile(targetPath);
  return createHash("sha256").update(content).digest("hex");
}

function daemonBinaryName() {
  return process.platform === "win32" ? "mavryd.exe" : "mavryd";
}
