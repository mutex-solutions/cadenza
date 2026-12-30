// Read the draft before reopening: leaving the editor again could itself keep a version.
import type { Client } from "@cadenza/app-transport";
import type { Page } from "@playwright/test";
import { canvasText, writeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";

async function savedNote(page: Page, client: Client) {
  await page.goto("/new");
  await writeCanvas(page, "Spring list\n\nPlant peas");
  await expect.poll(() => page.url()).toContain("/new/");
  const params = { id: page.url().split("/").pop() ?? "" };
  const draft = () => client.call("draft", { params });
  const saved = await draft();
  expect(saved.base_version ?? 0).toBe(0);
  return { draft, saved };
}

test("navigation dispatches a keep for the saved new note", async ({ cadenza, page }) => {
  // Navigation can drop even a keepalive. Record dispatch after native fetch returns, across the
  // same-origin navigation. TestANewNoteCanStartForTheOwnerOnly checks the first eligible Go sweep.
  await page.addInitScript(() => {
    const send = window.fetch.bind(window);
    window.fetch = (input, init) => {
      const response = send(input, init);
      if (init?.keepalive && init.method === "POST") {
        const url = new URL(input instanceof Request ? input.url : String(input), location.href);
        if (url.origin === location.origin && url.searchParams.get("keep") === "true") {
          sessionStorage.setItem("note-exit", `${url.pathname}:${url.searchParams.get("revision")}`);
        }
      }
      return response;
    };
  });
  const { draft, saved } = await savedNote(page, cadenza.owner.client);
  const dispatch = () => page.evaluate(() => sessionStorage.getItem("note-exit"));
  expect(await dispatch()).toBeNull();
  await page.goto("/api/v1/version");
  expect(await dispatch()).toBe(`/api/v1/drafts/${saved.id}/publish:${saved.revision}`);
  expect(await draft()).toMatchObject({ live: true, revision: saved.revision, body: expect.stringContaining("Plant peas") });
});

for (const exit of ["tab close", "Back"]) {
  test(`a saved new note has its first version after ${exit}`, async ({ cadenza, page, context }) => {
    const { client } = cadenza.owner;
    const { draft } = await savedNote(page, client);
    if (exit === "tab close") await page.close();
    else await page.getByRole("button", { name: "‹ Library" }).click();
    await expect.poll(async () => (await draft()).base_version ?? 0).toBe(1);
    const id = (await draft()).artifact_id ?? "";
    expect(await client.call("artifact-access", { params: { id } })).toMatchObject({ readers: 0, hidden: true });
    const again = await context.newPage();
    await again.goto(`/a/${id}/edit`);
    await expect(canvasText(again)).toContainText("Plant peas");
    expect((await draft()).base_version).toBe(1);
  });
}
