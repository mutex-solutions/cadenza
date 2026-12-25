import type { CliResult, Machine, Session } from "../agent.ts";

export interface Posted {
  thread: string;
  post: string;
  question?: string;
}

interface Waited {
  question: string;
  status: string;
  answer?: { id: string; choice?: string; text?: string; verdict?: string; post?: string };
}

type WaitEnd = Waited & { code: number; stderr: string };

/** One agent session on its own machine, working through the real CLI. */
export class Agent {
  constructor(
    readonly machine: Machine,
    readonly session: Session,
  ) {}

  run(...args: string[]): Promise<CliResult> {
    return this.machine.run(this.session, args);
  }

  json<T>(...args: string[]): Promise<T> {
    return this.machine.json<T>(this.session, args);
  }

  /** Posts a Markdown file: a new artifact, or what more says (--artifact, --retry-id, --review). */
  async post(title: string, text: string, ...more: string[]): Promise<Posted> {
    return this.json(...(await this.postArgs(title, text, ...more)));
  }

  /** The command post runs, for cases where it may fail or runs twice. */
  async postArgs(title: string, text: string, ...more: string[]): Promise<string[]> {
    const name = `${title.replace(/\W+/g, "-")}-${crypto.randomUUID()}.md`;
    return ["post", "--title", title, ...more, await this.machine.file(this.session, name, `# ${title}\n\n${text}\n`)];
  }

  /** Asks about a post, with choices; returns the question's id. */
  async ask(text: string, about: string, ...choices: string[]): Promise<string> {
    const out = await this.json<{ question: string }>("ask", text, "--about", about, ...choices.flatMap((c) => ["--choice", c]));
    return out.question;
  }

  /** Waits for an answer as an agent does in the background; the exit code says how it ended. */
  async wait(question: string, timeout = "30s", hear?: (text: string) => void): Promise<WaitEnd> {
    const r = await this.machine.run(this.session, ["wait", question, "--timeout", timeout], hear);
    const out = (r.stdout.trim() ? JSON.parse(r.stdout) : { question, status: "" }) as Waited;
    return { ...out, code: r.code, stderr: r.stderr };
  }

  /** A wait that will lose its server: cut resolves once the CLI says it can't reach it and tries again. */
  waitThroughCut(question: string): { cut: Promise<void>; answer: Promise<WaitEnd> } {
    let noticed = () => {};
    const cut = new Promise<void>((resolve) => (noticed = resolve));
    return { cut, answer: this.wait(question, "50s", (text) => /retrying/.test(text) && noticed()) };
  }
}
