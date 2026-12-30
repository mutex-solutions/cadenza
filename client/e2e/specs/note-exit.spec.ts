// Read the draft before reopening: leaving the editor again could itself keep a version.
import { canvasText, writeCanvas } from "../src/canvas.ts";
import { emptyTest as test, expect } from "../src/fixtures.ts";

for (const exit of ["navigation", "tab close", "Back"]) {
  test(`a saved new note has its first version after ${exit}`, async ({ cadenza, page, context }) => {
    const { client } = cadenza.owner;
    await page.goto("/new");
    await writeCanvas(page, "Spring list\n\nPlant peas");
    await expect.poll(() => page.url()).toContain("/new/");
    const params = { id: page.url().split("/").pop() ?? "" };
    const draft = () => client.call("draft", { params });
    expect((await draft()).base_version ?? 0).toBe(0);
    if (exit === "navigation") await page.goto("/api/v1/version");
    else if (exit === "tab close") await page.close();
    else await page.getByRole("button", { name: "‹ Library" }).click();
    // A keepalive can leave during pagehide without the page seeing an answer. Check delivery here,
    // not just dispatch: the server also keeps live drafts after five quiet minutes without a browser.
    await expect.poll(async () => (await draft()).base_version ?? 0).toBe(1);
    const id = (await draft()).artifact_id ?? "";
    expect(await client.call("artifact-access", { params: { id } })).toMatchObject({ readers: 0, hidden: true });
    const again = await context.newPage();
    await again.goto(`/a/${id}/edit`);
    await expect(canvasText(again)).toContainText("Plant peas");
    expect((await draft()).base_version).toBe(1);
  });
}
