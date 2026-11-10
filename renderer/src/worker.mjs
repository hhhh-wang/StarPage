import { spawn } from "node:child_process";

console.log("Starting StarPage renderer through Go/Chromium entrypoint...");
const child = spawn("go", ["run", "../cmd/renderer"], {
  cwd: new URL("..", import.meta.url),
  env: process.env,
  stdio: "inherit",
});

for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, () => child.kill(signal));
}

child.on("exit", (code, signal) => {
  if (signal) {
    process.kill(process.pid, signal);
    return;
  }
  process.exit(code ?? 1);
});
