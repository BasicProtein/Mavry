import { spawn } from "node:child_process";
import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const currentFile = fileURLToPath(import.meta.url);
const desktopRoot = path.resolve(path.dirname(currentFile), "..");
const electronBin = process.platform === "win32"
  ? path.join(desktopRoot, "node_modules/.bin/electron.cmd")
  : path.join(desktopRoot, "node_modules/.bin/electron");

if (!await fileExists(electronBin)) {
  console.error("Electron is not installed. Run pnpm install before desktop smoke start.");
  process.exit(2);
}

const child = spawn(electronBin, ["."], {
  cwd: desktopRoot,
  env: {
    ...process.env,
    MAVRY_DESKTOP_SMOKE_TIMEOUT_MS: process.env.MAVRY_DESKTOP_SMOKE_TIMEOUT_MS || "4500",
  },
  stdio: ["ignore", "pipe", "pipe"],
  windowsHide: true,
});

let output = "";
child.stdout.on("data", (chunk) => {
  const text = chunk.toString();
  output += text;
  process.stdout.write(text);
});
child.stderr.on("data", (chunk) => {
  const text = chunk.toString();
  output += text;
  process.stderr.write(text);
});
child.once("error", (error) => {
  console.error(error.message);
  process.exit(1);
});
child.once("exit", (code) => {
  if (code === 0) {
    console.log("Desktop smoke start completed.");
    return;
  }
  console.error(`Desktop smoke start exited with code ${code}`);
  if (!output.trim()) {
    console.error("No output was captured.");
  }
  process.exit(code ?? 1);
});

async function fileExists(targetPath) {
  try {
    const stat = await fs.stat(targetPath);
    return stat.isFile();
  } catch {
    return false;
  }
}
