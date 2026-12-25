import type { Client } from "@cadenza/app-transport";
import { expect, type Locator, type Page } from "@playwright/test";

/** Writes and publishes a canvas as the client's account; returns its id. */
export async function makeCanvas(client: Client, title: string, body: string): Promise<string> {
  const draft = await client.call("draft-save", { body: { title, body } });
  return (await client.call("draft-publish", { params: { id: draft.id } })).artifact_id;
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
export const canvasText = (page: Page): Locator => page.getByRole("textbox", { name: "Canvas text" });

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
