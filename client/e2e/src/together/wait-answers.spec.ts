import { uploadFiles } from "@cadenza/app-transport";
import type { Cadenza } from "../fixtures.ts";
import { expect, test } from "./fixtures.ts";
import { allowEditing, asOwner } from "./next.ts";

// What `cadenza wait` gives: each session its own answers, a second one as a correction, and nothing that isn't for it.

const choices = ["Behind a link", "Always open"] as const;
const png = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");

async function answer(cadenza: Cadenza, question: string, body: object): Promise<string> {
  const sent = await asOwner(cadenza.server, cadenza.owner, "POST", `questions/${question}/answer`, body);
  expect(sent.status, JSON.stringify(sent.body)).toBeLessThan(300);
  return (sent.body as { reply: string }).reply;
}

test("every wait on a question gets the answer, then the correction marked as one, and the form closes", async ({ claude, laptop }) => {
  const { thread, post } = await claude.post("Checkout plan", "One.");
  const question = await claude.ask("Where does the promo field go?", post, ...choices);
  const waits = [claude.wait(question), claude.wait(question)];
  const { page } = laptop;
  await laptop.read(thread);
  await page.getByRole("radio", { name: choices[0] }).click();
  await page.getByRole("button", { name: "Send", exact: true }).dblclick();
  const got = await Promise.all(waits);
  for (const g of got) {
    expect(g, g.stderr).toMatchObject({ code: 0, status: "answered", answer: { id: got[0]!.answer!.id, choice: choices[0] } });
    expect(g.answer).not.toHaveProperty("correction");
  }

  const card = laptop.card(/You answered/);
  await card.getByRole("button", { name: "Answer again" }).click();
  await card.getByRole("radio", { name: choices[1] }).click();
  await card.getByRole("button", { name: /^Send/ }).click();
  await expect(card).toContainText("Not picked up yet");
  const fixed = await claude.wait(question);
  expect(fixed, fixed.stderr).toMatchObject({ code: 0, answer: { choice: choices[1], correction: true } });
  // Waiting once more says the same.
  expect(await claude.wait(question)).toMatchObject({ code: 0, answer: { id: fixed.answer!.id, correction: true } });
  await expect(card.getByRole("button", { name: "Answer again" })).toBeVisible();
  await expect(card.getByRole("form")).toHaveCount(0);
});

test("an editor gets its own answers while it may edit; the maker reads them as words once they are picked up", async ({
  cadenza,
  claude,
  codex,
}) => {
  const { thread, post } = await claude.post("Checkout plan", "One.");
  await allowEditing(cadenza, codex, thread);
  const question = await codex.ask("For the editor?", post, ...choices);
  const [file] = await uploadFiles(cadenza.owner.client, [{ data: new Blob([png]), name: "shot.png", type: "image/png" }]);
  await answer(cadenza, question, { choice: choices[0], text: "Codex only", files: [file] });
  const early = await claude.run("wait", question, "--timeout", "1s");
  expect(early.stdout + early.stderr).not.toContain("Codex only");
  const own = await codex.wait(question);
  expect(own, own.stderr).toMatchObject({ code: 0, answer: { text: "Codex only" } });
  expect((own.answer as unknown as { files: unknown[] }).files).toHaveLength(1);
  const history = await claude.run("wait", question, "--timeout", "1s");
  expect(history.stdout).toContain("Codex only");
  expect(history.stdout).not.toContain("shot.png");

  // Its editing taken away: the correction it hasn't picked up is for nobody.
  await answer(cadenza, question, { choice: choices[1], text: "Second thoughts", again: true });
  const { grants } = await cadenza.owner.client.call("grants");
  for (const g of grants.filter((x) => x.artifact_id === thread)) await cadenza.owner.client.call("grant-remove", { params: { id: g.id } });
  for (const agent of [codex, claude]) {
    const late = await agent.run("wait", question, "--timeout", "1s");
    expect(late.stdout + late.stderr).not.toContain("Second thoughts");
  }
});

test("an answer taken back before the agent had it leaves no correction, and one in a deleted artifact is still given", async ({
  cadenza,
  claude,
}) => {
  const { client } = cadenza.owner;
  const { thread, post } = await claude.post("Checkout plan", "One.");
  const question = await claude.ask("Taken back?", post, ...choices);
  await client.call("reply-take-back", { params: { id: await answer(cadenza, question, { choice: choices[0] }) } });
  expect(await claude.wait(question, "1s")).toMatchObject({ code: 2, status: "open" });
  await answer(cadenza, question, { choice: choices[1] });
  const got = await claude.wait(question);
  expect(got, got.stderr).toMatchObject({ code: 0, answer: { choice: choices[1] } });
  expect(got.answer).not.toHaveProperty("correction");

  const unread = await claude.ask("Unread at the delete?", post);
  await answer(cadenza, unread, { text: "Written before the delete" });
  await client.call("artifact-delete", { params: { id: thread } });
  expect(await claude.wait(unread, "1s")).toMatchObject({ code: 0, answer: { text: "Written before the delete" } });
});
