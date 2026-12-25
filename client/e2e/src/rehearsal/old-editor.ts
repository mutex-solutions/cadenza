import { join, dirname } from "node:path";
import { pathToFileURL } from "node:url";
import { createInterface } from "node:readline";

// The canvas editor of an earlier release, without its screen, against a newer server: the release's own code decides
// what to send and what to do with each refusal, and this script is the person. Beside it writes an app of today, whose
// canvases save themselves. tools/rehearsal starts it with
//
//   node --experimental-transform-types old-editor.ts <server url> <the release's app-state/src/artifact/drafts.ts>
//
// gives it one job per line and gets one line back for each: whether it went well and which texts must be on the server.

interface Text {
  title: string;
  body: string;
  files: unknown[];
}

/** What is used of the release's DraftHold. */
interface Hold {
  open(draftId?: string): Promise<{ text: Text; version?: number }>;
  save(text: Text): Promise<void>;
  publish(text: Text): Promise<{ artifact_id: string; version: number }>;
  discard(): Promise<void>;
  settle(choice: "both" | "mine", mine: Text): Text | Promise<Text>;
  told(): boolean | void;
}

interface Job {
  scenario: string;
  name: string;
  /** The person's sign-in, and the key of one of their agents. */
  token: string;
  agent: string;
  /** For a draft from before the upgrade. */
  artifact?: string;
  draft?: string;
  body?: string;
  archived?: boolean;
}

interface Result {
  wrote: string[];
  artifacts: string[];
  detail?: string;
}

const [server, editor] = process.argv.slice(2);
if (!server || !editor) throw new Error("run it through scripts/upgrade-rehearsal.sh");

const { DraftHold } = (await import(pathToFileURL(editor).href)) as { DraftHold: new (client: unknown, artifact?: string) => Hold };
const transport = join(dirname(editor), "../../../app-transport/src/index.ts");
const { createClient } = (await import(pathToFileURL(transport).href)) as {
  createClient: (o: { baseUrl: string; token: () => string }) => unknown;
};

const oldApp = (j: Job, artifact?: string) => new DraftHold(createClient({ baseUrl: server, token: () => j.token }), artifact);

function must(ok: boolean, what: string): void {
  if (!ok) throw new Error(what);
}

interface Answer {
  status: number;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any -- each caller knows its answer
  body: any;
}

async function call(token: string, method: string, path: string, body?: unknown): Promise<Answer> {
  const res = await fetch(`${server}/api/v1${path}`, {
    method,
    headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", Origin: server ?? "" },
    ...(body !== undefined && { body: JSON.stringify(body) }),
  });
  return { status: res.status, body: await res.json().catch(() => ({})) };
}

/** An app of today with one canvas open. */
class Today {
  id: string | undefined;
  revision = 0;
  artifact: string | undefined;

  constructor(private readonly j: Job) {}

  async save(body: string, more: object = {}): Promise<Answer> {
    const { id, revision, j } = this;
    const got = await call(j.token, "POST", "/drafts", { id, title: j.name, body, files: [], revision, live: true, ...more });
    if (got.status === 200) {
      this.id = got.body.id;
      this.revision = got.body.revision;
    }
    return got;
  }

  async write(body: string, more?: object): Promise<void> {
    const got = await this.save(body, more);
    must(got.status === 200, `today's app could not save: ${got.status} ${JSON.stringify(got.body)}`);
  }

  async keep(): Promise<void> {
    const got = await call(this.j.token, "POST", `/drafts/${this.id}/publish?revision=${this.revision}&keep=true`);
    must(got.status === 201, `today's app could not keep: ${got.status} ${JSON.stringify(got.body)}`);
    this.artifact = got.body.artifact_id;
  }
}

async function started(j: Job, body = "một"): Promise<Today & { artifact: string }> {
  const today = new Today(j);
  await today.write(body);
  await today.keep();
  return today as Today & { artifact: string };
}

async function versions(j: Job, artifact: string): Promise<string[]> {
  const { body } = await call(j.token, "GET", `/threads/${artifact}`);
  return (body.posts as { summary: string }[]).map((p) => p.summary);
}

async function wantLast(j: Job, artifact: string, n: number, text: string): Promise<void> {
  const got = await versions(j, artifact);
  must(got.length === n && got[n - 1] === text, `versions ${JSON.stringify(got)}, want ${n}, the last "${text}"`);
}

/** Presses Publish until it is done, keeping one's own text wherever the old app asks. */
async function press(hold: Hold, mine: Text): Promise<{ artifact: string; asked: string }> {
  let text = mine;
  const asked: string[] = [];
  for (let tries = 0; tries < 6; tries++) {
    try {
      await hold.save(text);
      const out = await hold.publish(text);
      return { artifact: out.artifact_id, asked: asked.length ? `asked: ${asked.join(", ")}` : "" };
    } catch (e) {
      const { name } = e as Error;
      if (name === "DraftConflict") text = await hold.settle("mine", text);
      else if (name === "DraftMoved") hold.told();
      else throw e;
      asked.push(name);
    }
  }
  throw new Error(`Publish never went through; it ${asked.join(", ")}`);
}

/** No agent may read words that are only in an old app's draft. */
async function agentDoesNotRead(j: Job, artifact: string, words: string): Promise<void> {
  const got = await call(j.agent, "GET", `/artifacts/${artifact}`);
  must(!JSON.stringify(got.body).includes(words), `an agent reads "${words}", which was not published`);
}

const scenarios: Record<string, (j: Job) => Promise<Result>> = {
  "goes on with a draft from before": async (j) => {
    const hold = oldApp(j, j.artifact);
    const { text } = await hold.open(j.draft);
    must(text.body === j.body, `opened with another text: ${text.body.slice(0, 80)}`);
    const mine = { ...text, body: `${text.body}\nThêm bằng app cũ.` };
    if (j.archived) {
      const refused = await press(hold, mine).then(
        () => "published",
        (e: Error) => e.message,
      );
      must(refused.endsWith("is archived"), `an archived canvas: ${refused}`);
      const kept = await call(j.token, "GET", `/drafts/${j.draft}`);
      must(kept.body.body === mine.body, "the refused text is not in the draft");
      const back = await call(j.token, "POST", `/threads/${j.artifact}/status`, { status: "active" });
      must(back.status === 200, `taking it out of the archive answered ${back.status}`);
    }
    const { artifact, asked } = await press(hold, mine);
    must(!j.artifact || artifact === j.artifact, "published to another canvas");
    return { wrote: [mine.body], artifacts: [artifact], detail: asked };
  },
  "writes in a canvas at rest": async (j) => {
    const today = await started(j);
    const hold = oldApp(j, today.artifact);
    const { text } = await hold.open();
    must(text.body === "một", `opened with "${text.body}"`);
    const mine = { ...text, body: "một\nhai của app cũ" };
    await hold.save(mine);
    await agentDoesNotRead(j, today.artifact, "hai của app cũ");
    await wantLast(j, today.artifact, 1, "một");
    const late = await today.save("một\nba");
    must(late.status === 409 && late.body.error.artifact_id === today.artifact, `today's app covered it: ${late.status}`);
    await press(hold, mine);
    await wantLast(j, today.artifact, 2, mine.body);
    return { wrote: ["một", mine.body], artifacts: [today.artifact] };
  },
  "goes on with what today's app is writing": async (j) => {
    const today = await started(j);
    await today.write("một\nđang viết");
    const hold = oldApp(j, today.artifact);
    const { text } = await hold.open();
    must(text.body === "một\nđang viết", `opened with "${text.body}"`);
    const mine = { ...text, body: "một\nđang viết\nrồi app cũ" };
    await hold.save(mine);
    await agentDoesNotRead(j, today.artifact, "rồi app cũ");
    must((await today.save("một\nđang viết nữa")).status === 409, "today's app covered the old app's text");
    await press(hold, mine);
    await wantLast(j, today.artifact, 2, mine.body);
    return { wrote: ["một", mine.body], artifacts: [today.artifact] };
  },
  "saves while today's app is writing": async (j) => {
    const today = await started(j);
    const hold = oldApp(j, today.artifact);
    const { text } = await hold.open();
    await today.write("một\nviết bằng app mới");
    const mine = { ...text, body: "một\nviết bằng app cũ" };
    const refused = await hold.save(mine).then(
      () => "",
      (e: Error) => e.name,
    );
    must(refused === "DraftConflict", `the old app was not asked: "${refused}"`);
    const { artifact } = await press(hold, await hold.settle("both", mine));
    must(artifact !== today.artifact, "Keep both made no new canvas");
    return { wrote: ["một\nviết bằng app mới", mine.body], artifacts: [today.artifact, artifact] };
  },
  "publishes text made from an earlier version": async (j) => {
    const today = await started(j);
    const hold = oldApp(j, today.artifact);
    const { text } = await hold.open();
    await today.write("một\nhai của app mới");
    await today.keep();
    const mine = { ...text, body: "một\nhai của app cũ" };
    const { asked } = await press(hold, mine);
    must(asked !== "", "the old app covered a version nobody told it about");
    await wantLast(j, today.artifact, 3, mine.body);
    return { wrote: ["một", "một\nhai của app mới", mine.body], artifacts: [today.artifact], detail: asked };
  },
  "makes a canvas today's app goes on with": async (j) => {
    const mine = { title: j.name, body: "app cũ viết", files: [] };
    const { artifact } = await press(oldApp(j), mine);
    const today = new Today(j);
    await today.write("app cũ viết\nrồi app mới", { artifact_id: artifact, base_version: 1 });
    await today.keep();
    await wantLast(j, artifact, 2, "app cũ viết\nrồi app mới");
    return { wrote: [mine.body, "app cũ viết\nrồi app mới"], artifacts: [artifact] };
  },
  "discards what today's app was writing": async (j) => {
    const today = await started(j);
    await today.write("một\nbỏ đi");
    const hold = oldApp(j, today.artifact);
    await hold.open();
    await hold.discard();
    await wantLast(j, today.artifact, 1, "một");
    must((await today.save("một\ngiữ lại")).status === 404, "the discarded draft took a save");
    today.id = undefined;
    today.revision = 0;
    await today.write("một\ngiữ lại", { artifact_id: today.artifact, base_version: 1 });
    await today.keep();
    return { wrote: ["một", "một\ngiữ lại"], artifacts: [today.artifact] };
  },
  "publishes a new canvas that is only for its owner": async (j) => {
    const today = new Today(j);
    await today.write("riêng tôi", { only_you: true });
    const hold = oldApp(j);
    const { text } = await hold.open(today.id);
    const { artifact } = await press(hold, { ...text, body: "riêng tôi, app cũ đăng" });
    const access = (await call(j.token, "GET", `/artifacts/${artifact}/access`)).body;
    must(access.rule === "owner" && access.hidden === true, `agents may read it: ${access.rule}, hidden ${access.hidden}`);
    const read = await call(j.agent, "GET", `/artifacts/${artifact}`);
    must(read.status === 404, `an agent got ${read.status}`);
    return { wrote: ["riêng tôi, app cũ đăng"], artifacts: [artifact] };
  },
};

for await (const line of createInterface({ input: process.stdin })) {
  const j = JSON.parse(line) as Job;
  let said: object;
  try {
    const run = scenarios[j.scenario];
    if (!run) throw new Error("no such scenario");
    said = { ok: true, ...(await run(j)) };
  } catch (e) {
    said = { ok: false, detail: `${(e as Error).name}: ${(e as Error).message}` };
  }
  process.stdout.write(`${JSON.stringify(said)}\n`);
}
