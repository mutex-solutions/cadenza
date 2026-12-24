import { spawn, type ChildProcess } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { join } from "node:path";
import { scratchDir, serverBin } from "./paths.ts";

/** A real cadenza-server on a free local port, with its own data folder. */
export interface RunningServer {
  readonly url: string;
  /** Scratch folder for this server's database, files and fake machines. */
  readonly dir: string;
  /** What the server printed, for the report when a test fails. */
  log(): string;
  stop(): Promise<void>;
}

/** A server this process started, so it can also go down and come back. */
export interface OwnServer extends RunningServer {
  /** Stops the server while during runs, then starts it again at the same address with the same data. */
  outage(during: () => Promise<void>): Promise<void>;
}

const startTimeoutMs = 15_000;

/**
 * Starts a server in Local mode on SQLite in a fresh temp folder and waits
 * until it is healthy. env adds or overrides settings; a value of "" unsets
 * one (CADENZA_MODE: "" leaves the mode switchable). host is the name it is
 * opened by; it listens on 127.0.0.1 either way.
 */
export async function startServer(env: Record<string, string> = {}, host = "127.0.0.1"): Promise<OwnServer> {
  const dir = await mkdtemp(join(scratchDir, "server-"));
  const port = await freePort();
  const url = `http://${host}:${port}`;
  const output: string[] = [];
  const log = () => output.join("");
  const start = async () => {
    const proc = spawn(serverBin(), ["serve"], {
      env: {
        ...process.env,
        CADENZA_ADDR: `127.0.0.1:${port}`,
        CADENZA_PUBLIC_URL: url,
        CADENZA_DATA_DIR: join(dir, "data"),
        CADENZA_DATABASE: `sqlite:${join(dir, "data", "cadenza.db")}`,
        CADENZA_MODE: "local",
        // Share hosts in these tests are other servers on this computer.
        CADENZA_SHARE_HOSTS_LOOPBACK: "1",
        CADENZA_LOG_LEVEL: "warn",
        ...env,
      },
      stdio: ["ignore", "pipe", "pipe"],
    });
    proc.stdout?.on("data", (b: Buffer) => output.push(b.toString()));
    proc.stderr?.on("data", (b: Buffer) => output.push(b.toString()));
    try {
      await waitHealthy(url, proc);
    } catch (e) {
      proc.kill("SIGKILL");
      throw new Error(`cadenza-server did not start: ${(e as Error).message}\n${log()}`, { cause: e });
    }
    return proc;
  };
  let proc = await start();
  return {
    url,
    dir,
    log,
    outage: async (during) => {
      await end(proc);
      try {
        await during();
      } finally {
        proc = await start();
      }
    },
    stop: async () => {
      await end(proc);
      await rm(dir, { recursive: true, force: true });
    },
  };
}

/** A second server that holds public copies for the first: only a Public one takes host keys and copies. */
export function startShareHost(): Promise<RunningServer> {
  return startServer({ CADENZA_MODE: "public" });
}

export async function waitHealthy(url: string, proc: ChildProcess): Promise<void> {
  const deadline = Date.now() + startTimeoutMs;
  while (Date.now() < deadline) {
    if (proc.exitCode !== null) throw new Error(`exited with ${proc.exitCode}`);
    try {
      if ((await fetch(`${url}/healthz`)).ok) return;
    } catch {
      // Not listening yet: try again shortly.
    }
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(`not healthy after ${startTimeoutMs} ms`);
}

async function end(proc: ChildProcess): Promise<void> {
  if (proc.exitCode !== null) return;
  const exited = new Promise((r) => proc.once("exit", r));
  proc.kill("SIGTERM");
  await exited;
}

/** A port nothing listens on right now (the OS picks it). */
export function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const srv = createServer();
    srv.once("error", reject);
    srv.listen(0, "127.0.0.1", () => {
      const addr = srv.address();
      srv.close(() => (addr && typeof addr === "object" ? resolve(addr.port) : reject(new Error("no port"))));
    });
  });
}
