import type { Cadenza } from "../fixtures.ts";
import { exampleData } from "../seed.ts";
import type { Agent } from "./agent.ts";
import { expect } from "./fixtures.ts";
import { asOwner, scenario } from "./next.ts";

// Many questions with one post: each at its place or on top, answered one by one or sent together.

interface Asked {
  thread: string;
  post: string;
  questions: string[];
  warnings?: string[];
}

const plan = (n: number) =>
  Array.from({ length: n }, (_, i) => ({
    key: `k${i + 1}`,
    text: `Question number ${i + 1}?`,
    choices: ["Yes", "No"],
    recommend: "Yes",
    reason: "Less work.",
  }));

/** Posts a file with its questions. The one place that knows how the CLI takes them. */
async function askWith(agent: Agent, questions: object[], ...more: string[]): Promise<Asked> {
  const file = await agent.machine.file(agent.session, "questions.json", JSON.stringify(questions));
  return agent.json<Asked>(...(await agent.postArgs("Checkout plan", "The plan.", "--ask", `@${file}`, ...more)));
}

const send = (cadenza: Cadenza, thread: string, body: object) =>
  asOwner(cadenza.server, cadenza.owner, "POST", `threads/${thread}/answers`, body);

async function statuses(cadenza: Cadenza, thread: string): Promise<string[]> {
  return (await cadenza.owner.client.call("thread-view", { params: { id: thread } })).questions.map((q) => q.status);
}

scenario(
  "questions",
  "60 questions in one post: the bar counts them on both devices, one notification",
  async ({ cadenza, claude, laptop, phone }) => {
    const asked = await askWith(claude, plan(60));
    expect(asked.questions).toHaveLength(60);
    for (const d of [laptop, phone]) {
      await d.read(asked.thread);
      await expect(d.artifact.getByText(/60 left/)).toBeVisible();
    }
    await cadenza.owner.client.call("answer", { params: { id: asked.questions[0]! }, body: { choice: "Yes" } });
    for (const d of [laptop, phone]) await expect(d.artifact.getByText(/59 left/)).toBeVisible();
    const { events } = await cadenza.owner.client.call("events", { query: { after: 0 } });
    expect(events.filter((e) => e.kind === "question.asked")).toHaveLength(1);
  },
);

scenario(
  "questions",
  "Add to queue, then Send all: the agent hears nothing before, and everything after",
  async ({ cadenza, claude, laptop }) => {
    const asked = await askWith(claude, plan(2));
    await laptop.read(asked.thread);
    for (let i = 0; i < 2; i++) {
      const card = laptop.card(new RegExp(`Question number ${i + 1}\\?`));
      if (!(await card.isVisible())) await laptop.page.getByRole("button", { name: /next/i }).click();
      await card.getByRole("radio", { name: "No" }).click();
      await card.getByRole("button", { name: "Add to queue" }).click();
    }
    await expect(laptop.artifact.getByText(/2 waiting/)).toBeVisible();
    expect(await statuses(cadenza, asked.thread)).toEqual(["open", "open"]);
    await laptop.page.getByRole("button", { name: "Send all" }).first().click();
    for (const q of asked.questions) expect(await claude.wait(q)).toMatchObject({ code: 0, answer: { choice: "No" } });
  },
);

scenario(
  "questions",
  "both devices send their queue at the same moment: one counts whole, the other not at all",
  async ({ cadenza, claude }) => {
    const asked = await askWith(claude, plan(16));
    const queue = (device: string, choice: string) => ({
      send_id: `s_together_${device}`,
      answers: asked.questions.map((question_id) => ({ question_id, choice })),
    });
    const ends = await Promise.all([
      send(cadenza, asked.thread, queue("laptop", "Yes")),
      send(cadenza, asked.thread, queue("phone", "No")),
    ]);
    expect(ends.filter((e) => e.status < 300)).toHaveLength(1);
    const won = ends[0]!.status < 300 ? "Yes" : "No";
    const { replies } = await cadenza.owner.client.call("thread-view", { params: { id: asked.thread } });
    expect(replies.map((r) => r.choice)).toEqual(Array(16).fill(won));
  },
);

scenario("questions", "a send whose answer was lost in a crash, sent again: stored once", async ({ cadenza, claude }) => {
  const asked = await askWith(claude, plan(3));
  const body = { send_id: "s_together_crash", answers: asked.questions.map((question_id) => ({ question_id, choice: "Yes" })) };
  const lost = send(cadenza, asked.thread, body).catch(() => undefined);
  await cadenza.server.outage(async () => {}, "SIGKILL");
  await lost;
  expect((await send(cadenza, asked.thread, body)).status).toBeLessThan(300);
  expect((await send(cadenza, asked.thread, body)).body).toMatchObject({ replayed: true });
  expect((await cadenza.owner.client.call("thread-view", { params: { id: asked.thread } })).replies).toHaveLength(3);
});

scenario(
  "questions",
  "the agent takes a question back while you send the queue: all or nothing, and both hear the same",
  async ({ cadenza, claude }) => {
    for (let round = 0; round < 5; round++) {
      const asked = await askWith(claude, plan(4), "--retry-id", `withdraw-${round}`);
      const [sent, back] = await Promise.all([
        send(cadenza, asked.thread, {
          send_id: `s_together_round_${round}`,
          answers: asked.questions.map((question_id) => ({ question_id, choice: "Yes" })),
        }),
        claude.run("withdraw", asked.questions[2]!),
      ]);
      const all = await statuses(cadenza, asked.thread);
      if (sent.status < 300) {
        expect(back.code).toBe(1);
        expect(all).toEqual(Array(4).fill("answered"));
      } else {
        expect(back.code, back.stderr).toBe(0);
        expect(all).toEqual(["open", "open", "withdrawn", "open"]);
      }
    }
  },
);

scenario("questions", "skipped and unanswered never count as approved", async ({ cadenza, claude }) => {
  const asked = await askWith(
    claude,
    [1, 2, 3].map((n) => ({ key: `d${n}`, text: `Proposal ${n}`, proposal: `Do thing ${n}.` })),
  );
  const [first, second, third] = asked.questions;
  const sent = await send(cadenza, asked.thread, {
    send_id: "s_together_skip",
    answers: [
      { question_id: first, decision: "approve" },
      { question_id: second, skip: true },
    ],
  });
  expect(sent.body).toMatchObject({ open: 1 });
  expect(await claude.wait(first!)).toMatchObject({ code: 0, answer: { decision: "approve" } });
  const skipped = await claude.wait(second!);
  expect(skipped).toMatchObject({ code: 0, answer: { skipped: true } });
  expect(skipped.answer).not.toHaveProperty("decision");
  expect((await claude.wait(third!, "1s")).code).toBe(2);
});

scenario(
  "questions",
  "a question at a part shows after it, one without at the top, and answering doesn't move the page",
  async ({ claude, laptop }) => {
    const data = JSON.stringify(await exampleData("bug-fix"));
    const file = await claude.machine.file(
      claude.session,
      "placed.json",
      JSON.stringify([
        { text: "About the cause?", choices: ["Yes", "No"], at: "cause" },
        { text: "About all of it?", choices: ["Yes", "No"] },
        { text: "About nothing there is?", at: "nowhere" },
      ]),
    );
    const out = await claude.json<Asked>("post", "--title", "Fix", "--template", "bug-fix", "--data", data, "--ask", `@${file}`);
    expect(out.warnings?.join(" ")).toContain("nowhere");
    await laptop.read(out.thread);
    const placed = laptop.artifact.getByText("About the cause?");
    await placed.scrollIntoViewIfNeeded();
    const top = async (text: string) => (await laptop.artifact.getByText(text).first().boundingBox())!.y;
    expect(await top("About all of it?")).toBeLessThan(await top("About the cause?"));
    const card = laptop.card(/About the cause\?/);
    await card.getByRole("radio", { name: "Yes" }).click();
    // Only what sending does counts: reaching for the button may scroll by itself.
    const button = card.getByRole("button", { name: "Send", exact: true });
    await button.hover();
    // Where the reader sees the part. What is above it may get shorter: then the scroll place follows, and the part stays.
    const place = async () => (await laptop.artifact.getByRole("heading", { name: "Cause" }).boundingBox())!.y;
    const before = await place();
    await button.click();
    await expect(laptop.artifact.getByText(/You answered/)).toBeVisible();
    expect(Math.abs((await place()) - before)).toBeLessThanOrEqual(1);
  },
);
