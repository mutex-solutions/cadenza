import { mkdtemp } from "node:fs/promises";
import { join } from "node:path";
import { chromium, type BrowserContext, type Page } from "@playwright/test";
import { Machine, type Session } from "./agent.ts";
import { sessionCookie, signInOwner, type Owner } from "./owner.ts";
import { scratchDir } from "./paths.ts";
import { exampleData } from "./seed.ts";
import { startServer, type OwnServer } from "./server.ts";

/** A browser with its own profile on disk, so that it can really be closed and opened again. */
export class Profile {
  private ctx: BrowserContext | undefined;
  private constructor(
    private readonly dir: string,
    private readonly url: string,
    private token: string,
    private readonly look: { width: number; dark: boolean },
  ) {}

  static async create(url: string, token: string, look = { width: 1440, dark: false }): Promise<Profile> {
    return new Profile(await mkdtemp(join(scratchDir, "profile-")), url, token, look);
  }

  /** Starts the browser (or uses the one that runs) and opens a tab at path. */
  async tab(path: string): Promise<Page> {
    if (!this.ctx) {
      this.ctx = await chromium.launchPersistentContext(this.dir, {
        viewport: { width: this.look.width, height: this.look.width < 600 ? 844 : 900 },
        colorScheme: this.look.dark ? "dark" : "light",
      });
      await this.signIn(this.token);
    }
    const page = await this.ctx.newPage();
    await page.goto(this.url + path);
    return page;
  }

  get context(): BrowserContext {
    if (!this.ctx) throw new Error("the browser is closed");
    return this.ctx;
  }

  /** The browser holds this session from now on; "" is a sign-in that ran out. */
  async signIn(token: string): Promise<void> {
    this.token = token;
    await this.context.clearCookies({ name: sessionCookie });
    if (token) await this.context.addCookies([{ name: sessionCookie, value: token, url: this.url }]);
  }

  /** Closes every tab and the browser itself. */
  async close(): Promise<void> {
    await this.ctx?.close();
    this.ctx = undefined;
  }
}

/** A server of one test, with an agent machine on it. */
export interface Alone {
  server: OwnServer;
  owner: Owner;
  machine: Machine;
  claude: Session;
  codex: Session;
  /** Posts an artifact as an agent and asks about it. */
  ask(session: Session, title: string, question: string, choices?: string[]): Promise<{ thread: string; question: string; post: string }>;
  /** What the agent waiting on a question gets now: 0 answered, 2 still open. */
  waits(session: Session, question: string): Promise<{ code: number; stdout: string }>;
}

export async function alone(): Promise<Alone> {
  const server = await startServer();
  const owner = await signInOwner(server.url);
  const machine = await Machine.pair(server.url, owner, "vm0", server.dir);
  // Not a plan: that one asks for your OK by itself.
  const data = JSON.stringify(await exampleData("incident"));
  return {
    server,
    owner,
    machine,
    claude: { agent: "claude-code", id: "unsent-claude", repo: "shop-web" },
    codex: { agent: "codex", id: "unsent-codex", repo: "infra" },
    ask: async (session, title, question, choices = []) => {
      const args = ["post", "--new", "--title", title, "--template", "incident", "--data", data];
      const out = await machine.json<{ thread: string; post: string }>(session, args);
      const asked = await machine.json<{ question: string }>(session, [
        "ask",
        question,
        ...choices.flatMap((c) => ["--choice", c]),
        "--artifact",
        out.thread,
        "--about",
        out.post,
      ]);
      return { ...out, question: asked.question };
    },
    waits: (session, question) => machine.run(session, ["wait", question, "--timeout", "1s"]),
  };
}
