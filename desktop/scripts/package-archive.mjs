import fs from "node:fs/promises";
import path from "node:path";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";
import { createHash } from "node:crypto";

const currentFile = fileURLToPath(import.meta.url);
const desktopRoot = path.resolve(path.dirname(currentFile), "..");
const distRoot = path.join(desktopRoot, "dist");
const bundleDir = path.join(distRoot, "desktop-bundle");
const releaseDir = path.join(distRoot, "release");

await run("node", [path.join(desktopRoot, "scripts/bundle.mjs")], desktopRoot);
await fs.mkdir(releaseDir, { recursive: true });

const packageInfo = JSON.parse(await fs.readFile(path.join(desktopRoot, "package.json"), "utf8"));
const bundleManifest = JSON.parse(await fs.readFile(path.join(bundleDir, "bundle-manifest.json"), "utf8"));
const archiveBaseName = `${packageInfo.name.replace("@", "").replace("/", "-")}-${packageInfo.version}-${process.platform}-${process.arch}`;
const archivePath = path.join(releaseDir, `${archiveBaseName}.zip`);

await removeIfExists(archivePath);
await createZipArchive({ sourceDir: bundleDir, archivePath });

const archiveStat = await fs.stat(archivePath);
const archiveSha256 = await sha256File(archivePath);
const updateManifest = {
  generatedAt: new Date().toISOString(),
  name: packageInfo.name,
  version: packageInfo.version,
  platform: process.platform,
  arch: process.arch,
  archive: path.basename(archivePath),
  size: archiveStat.size,
  checksum: {
    sha256: archiveSha256,
  },
  bundle: {
    fileCount: bundleManifest.fileCount,
    daemonBundled: Boolean(bundleManifest.daemon?.bundled),
  },
  update: {
    channel: process.env.MAVRY_UPDATE_CHANNEL || "local",
    strategy: "manual-download",
  },
};

await fs.writeFile(path.join(releaseDir, "update-manifest.json"), `${JSON.stringify(updateManifest, null, 2)}\n`, "utf8");
console.log(`Desktop archive written to ${archivePath}`);

async function sha256File(targetPath) {
  const content = await fs.readFile(targetPath);
  return createHash("sha256").update(content).digest("hex");
}

async function createZipArchive({ sourceDir, archivePath }) {
  if (process.platform === "win32") {
    await run("powershell", [
      "-NoProfile",
      "-Command",
      "Compress-Archive -LiteralPath $env:MAVRY_ARCHIVE_SOURCE -DestinationPath $env:MAVRY_ARCHIVE_DESTINATION -Force",
    ], desktopRoot, {
      sourceDir,
      archivePath,
    });
    return;
  }
  await run("zip", ["-qr", archivePath, "."], sourceDir);
}

async function removeIfExists(targetPath) {
  await fs.rm(targetPath, { force: true });
}

function run(command, args, cwd, extraEnv = {}) {
  return new Promise((resolve, reject) => {
    const env = {
      ...process.env,
      MAVRY_ARCHIVE_SOURCE: extraEnv.sourceDir ?? "",
      MAVRY_ARCHIVE_DESTINATION: extraEnv.archivePath ?? "",
    };
    const child = spawn(command, args, { cwd, env, stdio: "inherit", windowsHide: true });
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
