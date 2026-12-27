import type { Client } from "@cadenza/app-transport";
import { expect, type Locator, type Page } from "@playwright/test";

/** Writes and publishes a canvas agents see the title of, as the client's account; returns its id. A new one is Only you. */
export async function makeCanvas(client: Client, title: string, body: string): Promise<string> {
  const draft = await client.call("draft-save", { body: { title, body } });
  const { artifact_id: id } = await client.call("draft-publish", { params: { id: draft.id } });
  await client.call("artifact-access-set", { params: { id }, body: { rule: "follow", hidden: false } });
  return id;
}

/** Publishes the next version of a canvas, so copies of the last one are behind. */
export async function newVersion(client: Client, id: string): Promise<void> {
  const v = await client.call("thread-view", { params: { id } });
  const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
  const body = `${latest?.summary ?? ""}\n\nSay **Order total**, never Grand total.`;
  const draft = await client.call("draft-save", { body: { artifact_id: id, title: v.thread.title, body, files: [] } });
  await client.call("draft-publish", { params: { id: draft.id } });
}

/** The page a canvas is written on. */
export const canvasText = (page: Page): Locator => page.getByRole("textbox", { name: "Note text" });

/** The page says the server has what was typed. Saving waits for a pause in typing first. */
export async function expectSaved(page: Page): Promise<void> {
  await expect(page.getByRole("status").filter({ hasText: /^Saved$/ })).toBeVisible({ timeout: 20_000 });
}

/** Puts text in at the start, as a paste does, and waits until the server has it. The first line is the title. */
export async function writeCanvas(page: Page, text: string): Promise<void> {
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+Home");
  await page.keyboard.insertText(text);
  await expectSaved(page);
}

/** A canvas's text as the server has it: what is being written if anything is, or else its latest version. */
export async function canvasBody(client: Client, id: string): Promise<string> {
  const v = await client.call("thread-view", { params: { id } });
  if (v.draft) return (await client.call("draft", { params: { id: v.draft.id } })).body;
  const latest = [...v.posts].sort((a, b) => b.seq - a.seq)[0];
  return latest?.summary ?? "";
}

/** Every canvas text the server has for this account: what is being written, and the latest version of each canvas. */
export async function canvasTexts(client: Client): Promise<string[]> {
  const drafts = (await client.call("drafts", {})).drafts;
  const written = await Promise.all(drafts.map(async (d) => (await client.call("draft", { params: { id: d.id } })).body));
  const canvases = (await client.call("library", {})).items.filter((i) => i.canvas_version);
  return [...written, ...(await Promise.all(canvases.map((c) => canvasBody(client, c.id))))];
}

/** Every version of every canvas of this account, as text. */
export async function canvasVersions(client: Client): Promise<string[]> {
  const canvases = (await client.call("library", {})).items.filter((i) => i.canvas_version);
  const views = await Promise.all(canvases.map((c) => client.call("thread-view", { params: { id: c.id } })));
  return views.flatMap((v) => v.posts.map((p) => p.summary ?? ""));
}

/** The page says the server does not have what was typed. */
export const notSaved = (page: Page): Locator => page.getByRole("button", { name: "Not saved. Try again" });

/** Replaces the whole text, as a paste over everything does. The first line is the title. */
export async function replaceCanvas(page: Page, text: string): Promise<void> {
  await canvasText(page).click();
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.insertText(text);
}
