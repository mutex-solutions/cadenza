import { expect, test } from "./fixtures.ts";

const choices = ["Behind a link", "Always open"];

test("words typed while the agent posts a new version stay, and go to the question they were for", async ({ claude, laptop }) => {
  const first = await claude.post("Checkout plan", "The promo field, version one.");
  const question = await claude.ask("Where does the promo field go?", first.post, ...choices);
  const waiting = claude.wait(question);
  await laptop.read(first.thread);
  await laptop.page.getByRole("radio", { name: "Behind a link" }).click();
  const note = laptop.page.getByRole("textbox", { name: /note/i });
  await note.fill("As on the old page");

  await claude.post("Checkout plan", "The promo field, version two.", "--artifact", first.thread);
  // The new version is known to the page before the words are checked.
  await expect(laptop.page.getByRole("tablist", { name: "Versions" }).getByRole("tab")).toHaveCount(2);
  await expect(note).toHaveValue("As on the old page");
  await laptop.page.getByRole("button", { name: "Send" }).click();

  const got = await waiting;
  expect(got).toMatchObject({ code: 0, status: "answered", answer: { choice: "Behind a link", text: "As on the old page" } });
});

test("an answer and a new version at the same moment: the agent gets exactly what you sent", async ({ cadenza, claude }) => {
  const { client } = cadenza.owner;
  const { thread, post } = await claude.post("Checkout plan", "Version one.");
  for (let round = 0; round < 6; round++) {
    const question = await claude.ask(`Round ${round}: where does the promo field go?`, post, ...choices);
    const args = await claude.postArgs("Checkout plan", `Round ${round}.`, "--artifact", thread);
    const [answer, version] = await Promise.all([
      client.call("answer", { params: { id: question }, body: { choice: choices[round % 2], text: `Round ${round}` } }),
      claude.run(...args),
    ]);
    expect(version.code, version.stderr).toBe(0);
    const got = await claude.wait(question, "5s");
    expect(got).toMatchObject({ code: 0, answer: { id: answer.reply, choice: choices[round % 2], text: `Round ${round}` } });
  }
  const view = await client.call("thread-view", { params: { id: thread } });
  expect(view.posts.map((p) => p.seq)).toEqual([1, 2, 3, 4, 5, 6, 7]);
  expect(view.questions.map((q) => q.status)).toEqual(Array(6).fill("answered"));
});

test("an approval and a new round at the same moment: never an approval of work you didn't see", async ({ cadenza, claude }) => {
  const { client } = cadenza.owner;
  let round = await claude.post("Checkout plan", "Round 0.", "--review");
  const { thread } = round;
  for (let n = 1; n <= 6; n++) {
    const question = round.question!;
    const seen = round.post;
    const args = await claude.postArgs("Checkout plan", `Round ${n}.`, "--artifact", thread, "--review");
    const [approved, next] = await Promise.all([
      client.call("answer", { params: { id: question }, body: { verdict: "approve", post_id: seen } }).then(
        (r) => r.reply,
        () => undefined,
      ),
      claude.run(...args),
    ]);
    expect(next.code, next.stderr).toBe(0);
    const got = await claude.wait(question, "5s");
    // Approved before the new round, or refused after it: the agent hears the same as the person.
    if (approved) expect(got).toMatchObject({ code: 0, answer: { id: approved, verdict: "approve", post: seen } });
    else expect(got).toMatchObject({ code: 4, status: "replaced" });
    round = JSON.parse(next.stdout) as typeof round;
    const open = (await client.call("thread-view", { params: { id: thread } })).questions.filter((q) => q.status === "open");
    expect(open.map((q) => q.id)).toEqual([round.question]);
  }
});

test("both devices answer at the same moment: one answer counts, and both see it", async ({ claude, laptop, phone }) => {
  const { thread, post } = await claude.post("Checkout plan", "Version one.");
  const question = await claude.ask("Where does the promo field go?", post, ...choices);
  const waiting = claude.wait(question);
  for (const d of [laptop, phone]) await d.read(thread);
  await laptop.page.getByRole("radio", { name: "Behind a link" }).click();
  await phone.page.getByRole("radio", { name: "Always open" }).click();
  await Promise.all([laptop, phone].map((d) => d.page.getByRole("button", { name: "Send" }).click()));

  const got = await waiting;
  expect(got.code).toBe(0);
  expect(choices).toContain(got.answer?.choice);
  for (const d of [laptop, phone]) await expect(d.card(/You answered/)).toContainText(got.answer!.choice!);
});
