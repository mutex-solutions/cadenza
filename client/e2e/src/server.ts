import { spawn, type ChildProcess } from "node:child_process";
import { randomInt } from "node:crypto";
import { cp, mkdtemp, rm } from "node:fs/promises";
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
  /**
   * Stops the server while during runs, then starts it again at the same address with the same data. SIGTERM is an
   * update or a reboot, SIGKILL a crash.
   */
  outage(during: () => Promise<void>, signal?: "SIGTERM" | "SIGKILL"): Promise<void>;
  /**
   * Keeps a copy of everything in dir as it is now. The function it returns throws away what happened since and starts
   * the server again from that copy, at the same address.
   */
  keep(): Promise<() => Promise<void>>;
  /** Sets the server up anew at the same address, with nothing in it. */
  anew(): Promise<void>;
}

const startTimeoutMs = 15_000;

/**
 * Starts a server in Local mode on SQLite in a fresh temp folder and waits
 * until it is healthy. env adds or overrides settings; a value of "" unsets
 * one (CADENZA_MODE: "" leaves the mode switchable). host is the name it is
 * opened by; it listens on 127.0.0.1, or on ::1 when host is "[::1]". bin is the server to run:
 * this build's, or an earlier release's.
 */
export async function startServer(env: Record<string, string> = {}, host = "127.0.0.1", bin = serverBin()): Promise<OwnServer> {
  const dir = await mkdtemp(join(scratchDir, "server-"));
  const port = await freePort();
  const url = `http://${host}:${port}`;
  const output: string[] = [];
  const log = () => output.join("");
  const start = async () => {
    const proc = spawn(bin, ["serve"], {
      env: {
        ...process.env,
        CADENZA_ADDR: `${host === "[::1]" ? host : "127.0.0.1"}:${port}`,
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
  const kept = `${dir}-kept`;
  const copy = { recursive: true, preserveTimestamps: true };
  return {
    url,
    dir,
    log,
    outage: async (during, signal) => {
      await end(proc, signal);
      try {
        await during();
      } finally {
        proc = await start();
      }
    },
    keep: async () => {
      // Stopped, so that the database is whole on disk.
      await end(proc);
      await cp(dir, kept, copy);
      proc = await start();
      return async () => {
        // Its data goes away, so it need not end in order.
        await end(proc, "SIGKILL");
        await rm(dir, { recursive: true, force: true, maxRetries: 5 });
        await cp(kept, dir, copy);
        proc = await start();
      };
    },
    anew: async () => {
      await end(proc, "SIGKILL");
      await rm(join(dir, "data"), { recursive: true, force: true, maxRetries: 5 });
      proc = await start();
    },
    stop: async () => {
      await end(proc);
      for (const d of [dir, kept]) await rm(d, { recursive: true, force: true });
    },
  };
}

/** A second server that holds public copies for the first: only a Public one takes host keys and copies. */
export function startShareHost(): Promise<OwnServer> {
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
    await new Promise((r) => setTimeout(r, 20));
  }
  throw new Error(`not healthy after ${startTimeoutMs} ms`);
}

async function end(proc: ChildProcess, signal: NodeJS.Signals = "SIGTERM"): Promise<void> {
  // One ended by a signal has no exit code.
  if (proc.exitCode !== null || proc.signalCode !== null) return;
  const exited = new Promise((r) => proc.once("exit", r));
  proc.kill(signal);
  await exited;
}

/**
 * A port nothing listens on right now, picked at random as the server picks its own: below the ports the OS gives to
 * outgoing connections, so other tests and programs don't take it while a server is down.
 */
export async function freePort(): Promise<number> {
  for (let i = 0; i < 50; i++) {
    const port = randomInt(20_000, 32_768);
    if (await isFree(port)) return port;
  }
  throw new Error("no free port between 20000 and 32767");
}

function isFree(port: number): Promise<boolean> {
  return new Promise((resolve) => {
    const srv = createServer();
    srv.once("error", () => resolve(false));
    srv.listen(port, "127.0.0.1", () => srv.close(() => resolve(true)));
  });
}
