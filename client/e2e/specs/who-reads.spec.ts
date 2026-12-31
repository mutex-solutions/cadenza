// What an artifact says agents see of it, on its page and in the library, beside what the server gives the agents.
import { uploadFiles, type Client } from "@cadenza/app-transport";
import { Machine, type Session } from "../src/agent.ts";
import { makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest as test } from "../src/fixtures.ts";
import { greyPng } from "../src/png.ts";
import { exampleData } from "../src/seed.ts";
import { sendCanvas } from "../src/seed-people.ts";

const session = (agent: string): Session => ({ agent, id: `who-reads-${agent}`, repo: "shop" });
const maker = session("codex");
const other = session("claude-code");

const TITLE = "Agents see the title";
const ONLY = "Only you";

/** The words for whether agents see the title, "" where that isn't the question. */
function signOf(titleSeen: boolean | undefined): string {
  if (titleSeen === undefined) return "";
  return titleSeen ? TITLE : ONLY;
}

/** What an agent sees of each artifact: "read" or "ask"; what it doesn't know of is missing. */
async function seenBy(machine: Machine, agent: Session): Promise<Map<string, string>> {
  const { artifacts } = await machine.json<{ artifacts: { id: string; access: string }[] }>(agent, ["list"]);
  return new Map(artifacts.map((a) => [a.id, a.access]));
}

async function makeDrawing(client: Client, title: string): Promise<string> {
  const scene = JSON.stringify({ type: "excalidraw", elements: [{ id: "a", type: "text", text: "One" }] });
  const type = "application/octet-stream";
  const [file, png, svg] = await uploadFiles(client, [
    { data: new Blob([scene]), name: "map.excalidraw", type },
    { data: new Blob([new Uint8Array(greyPng(120, 120))]), name: "map.png", type: "image/png" },
    { data: new Blob(["<svg xmlns='http://www.w3.org/2000/svg'/>"]), name: "map.svg", type },
  ]);
  const body = { title, file: file!, png: png!, svg: svg!, svg_dark: svg!, box: [0, 0, 120, 120] };
  return (await client.call("drawing-new", { body })).artifact_id;
}

/** How each kind is made: a title gives the id. */
function kindsOf(client: Client, first: Machine, data: unknown): Record<string, (title: string) => Promise<string>> {
  return {
    "agent's post": async (title) => {
      const args = ["post", "--new", "--title", title, "--template", "incident", "--data", JSON.stringify(data)];
      return (await first.json<{ thread: string }>(maker, args)).thread;
    },
    "page from a template": async (title) => (await client.call("page-new", { body: { template: "incident", data, title } })).artifact_id,
    note: (title) => makeCanvas(client, title, `# ${title}`),
    drawing: (title) => makeDrawing(client, title),
    upload: async (title) => {
      const files = await uploadFiles(client, [{ data: new Blob([title]), name: "a.txt", type: "application/octet-stream" }]);
      return (await client.call("artifact-upload", { body: { title, files } })).artifact_id;
    },
  };
}

test("the words under an artifact and in the library are what the server lets agents see", async ({ page, cadenza }) => {
  test.setTimeout(90_000);
  const { client } = cadenza.owner;
  const { url, dir } = cadenza.server;
  const mai = await cadenza.people!.join("mai", "Mai Tran");
  const first = await Machine.pair(url, cadenza.owner, "first", dir);
  const second = await Machine.pair(url, cadenza.owner, "second", dir);
  const hers = await Machine.pair(url, mai, "hers", dir);

  const then: Record<string, (id: string) => Promise<unknown>> = {
    "": async () => {},
    ", shared with a person": async (id) => {
      await client.call("share-give", { params: { id }, body: { to: "@mai", role: "view" } });
      await mai.client.call("shared-decide", { params: { id }, body: { decision: "once" } });
    },
    ", with an open link": (id) => client.call("share-link-create", { params: { id }, body: { role: "view", send_id: "press-0001" } }),
    ", archived": (id) => client.call("thread-status", { params: { id }, body: { status: "archived" } }),
  };

  const made: { name: string; id: string; follows: boolean }[] = [];
  for (const [kind, make] of Object.entries(kindsOf(client, first, await exampleData("incident")))) {
    for (const [how, change] of Object.entries(then)) {
      for (const rule of how ? ["owner"] : ["owner", "follow"]) {
        for (const hidden of [false, true]) {
          const name = `${kind}, ${rule}${hidden ? ", hidden" : ""}${how}`;
          const id = await make(name);
          await client.call("artifact-access-set", { params: { id }, body: { rule, hidden } });
          await change(id);
          made.push({ name, id, follows: rule === "follow" });
        }
      }
    }
  }

  const owners = [await seenBy(first, other), await seenBy(second, other)];
  const makers = await seenBy(first, maker);
  const maisAgent = await seenBy(hers, other);
  const rows = new Map(
    [
      ...(await client.call("library", { query: { limit: 100 } })).items,
      ...(await client.call("library", { query: { limit: 100, archived: true } })).items,
    ].map((it) => [it.id, it]),
  );
  const table: string[] = [];
  for (const { name, id, follows } of made) {
    const seen = owners.map((o) => o.get(id));
    const want = seen.includes("read") ? "" : seen.includes("ask") ? TITLE : ONLY;
    await page.goto(`/a/${id}`);
    await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();
    const line = page.locator(".cz-access-lines, .cz-note-access").first();
    // An agent's work that follows the level has no line.
    const agents = name.startsWith("agent");
    if (!(agents && follows)) await expect.soft(line, name).toContainText(want);
    const words = (await line.count()) ? await line.innerText() : "–";
    const row = rows.get(id)!;
    // The row takes its words from this: missing once an agent may read it.
    const label = signOf(row.access?.title_only);
    expect.soft(label, `the row: ${name}`).toBe(want);
    if (want && row.kind === "canvas") {
      const { hidden } = await client.call("artifact-access", { params: { id } });
      expect.soft(signOf(!hidden), `the note: ${name}`).toBe(want);
    }
    // Somebody else's agents know only of what was opened to that person.
    if (!name.includes("shared with")) expect.soft(maisAgent.get(id), name).toBeUndefined();
    table.push([name, ...seen, makers.get(id), maisAgent.get(id), words.replaceAll("\n", " "), label].map((x) => x || "–").join(" | "));
  }
  // A copy you were sent is no agent's to see: nothing says anything of agents.
  const mine = new Set(made.map((m) => m.id));
  await sendCanvas(mai.client, "Sent by Mai");
  const copies = (await client.call("library")).items.filter((it) => !mine.has(it.id) && it.title === "Sent by Mai");
  expect(copies.map((it) => it.access)).toEqual([undefined]);
  for (const agent of [other, maker]) expect((await seenBy(first, agent)).has(copies[0]!.id)).toBe(false);
  await test.info().attach("table", { body: table.join("\n") });
});
