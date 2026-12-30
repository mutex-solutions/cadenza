import { execFile, spawn } from "node:child_process";
import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { cliBin } from "./paths.ts";
import type { Owner } from "./owner.ts";

/** One agent session on a fake machine: what the CLI reads from the agent's environment. */
export interface Session {
  /** CADENZA_AGENT, e.g. "claude-code". */
  readonly agent: string;
  /** The agent's own session id (CADENZA_SESSION). */
  readonly id: string;
  /** Repository name; the session works in a checkout whose origin ends in it. */
  readonly repo: string;
}

export interface CliResult {
  readonly code: number;
  readonly stdout: string;
  readonly stderr: string;
}

/**
 * A machine paired with the server through the real `cadenza login`, with its
 * own config folder. Agents on it run the real CLI.
 */
export class Machine {
  private constructor(
    readonly name: string,
    private readonly dir: string,
    /** The CLI installed there: this build's, or an earlier release's. */
    private readonly bin = cliBin(),
    /** What else is in its environment. */
    private readonly more: NodeJS.ProcessEnv = {},
  ) {}

  /** A machine an earlier run paired under root (a mode stack's seed). */
  static attach(name: string, root: string): Machine {
    return new Machine(name, join(root, "machines", name));
  }

  /** Runs `cadenza login`, reads the pairing code it prints, and approves it as the owner. */
  static async pair(serverUrl: string, owner: Owner, name: string, root: string, bin?: string, more?: NodeJS.ProcessEnv): Promise<Machine> {
    const dir = join(root, "machines", name);
    await mkdir(dir, { recursive: true });
    const m = new Machine(name, dir, bin, more);
    const login = spawn(m.bin, ["login", serverUrl, "--name", name, "--no-browser"], { env: m.env() });
    let stderr = "";
    const exited = new Promise<number>((r) => login.once("exit", (c) => r(c ?? 1)));
    const code = await new Promise<string>((resolve, reject) => {
      login.stderr.on("data", (b: Buffer) => {
        stderr += b.toString();
        const found = /Pairing code: (\S+)/.exec(stderr);
        if (found?.[1]) resolve(found[1]);
      });
      void exited.then((c) => reject(new Error(`cadenza login exited with ${c}: ${stderr}`)));
    });
    await owner.client.call("pair-approve", { body: { code, name } });
    if ((await exited) !== 0) throw new Error(`cadenza login failed: ${stderr}`);
    return m;
  }

  /** Runs one CLI command as an agent session; never throws on a non-zero exit. hear gets stderr while it runs. */
  async run(session: Session, args: string[], hear?: (text: string) => void): Promise<CliResult> {
    const cwd = await this.checkout(session.repo);
    return new Promise((resolve) => {
      const cli = execFile(this.bin, args, { cwd, env: this.env(session) }, (err, stdout, stderr) => {
        const code = err ? (typeof err.code === "number" ? err.code : 1) : 0;
        resolve({ code, stdout, stderr });
      });
      if (hear) cli.stderr?.on("data", (b: string | Buffer) => hear(b.toString()));
    });
  }

  /** Runs a command that must succeed and returns its JSON output. */
  async json<T>(session: Session, args: string[]): Promise<T> {
    const r = await this.run(session, args);
    if (r.code !== 0) throw new Error(`cadenza ${args.join(" ")} exited with ${r.code}: ${r.stderr}`);
    return JSON.parse(r.stdout) as T;
  }

  /** Writes a file into the session's checkout, for posts that attach files. */
  async file(session: Session, name: string, content: string | Uint8Array): Promise<string> {
    const path = join(await this.checkout(session.repo), name);
    await writeFile(path, content);
    return path;
  }

  private env(session?: Session): NodeJS.ProcessEnv {
    // The CLI prints readable output by default; agents read JSON.
    const env: NodeJS.ProcessEnv = {
      PATH: process.env.PATH,
      HOME: this.dir,
      CADENZA_CONFIG_DIR: join(this.dir, "config"),
      CADENZA_OUTPUT: "json",
    };
    // A stack behind a local CA (scripts/modes/hosted.sh) hands the CLI its CA bundle.
    if (process.env.SSL_CERT_FILE) env.SSL_CERT_FILE = process.env.SSL_CERT_FILE;
    if (session) Object.assign(env, { CADENZA_AGENT: session.agent, CADENZA_SESSION: session.id });
    return Object.assign(env, this.more);
  }

  /** A folder that looks like a git checkout of the repo, so the CLI names the session's repo. */
  private async checkout(repo: string): Promise<string> {
    const dir = join(this.dir, "code", repo);
    await mkdir(join(dir, ".git"), { recursive: true });
    await writeFile(join(dir, ".git", "config"), `[remote "origin"]\n\turl = https://github.com/acme/${repo}.git\n`);
    return dir;
  }
}
