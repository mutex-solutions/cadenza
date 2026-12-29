// A source-only drawing must work before anyone has saved pictures in the editor.
import { expect, test } from "../src/fixtures.ts";
import { sessions } from "../src/scenario.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

test("renders the original and updated drawings from the CLI", async ({ app, page }) => {
  const machine = app.agentMachine("s1");
  const agent = app.agent("s1");
  const shape = { type: "text", id: "label", text: "Start", x: 20, y: 30, width: 100, height: 40, fontSize: 20, fontFamily: 6 };
  const file = await machine.file(sessions.s1, "route.excalidraw", JSON.stringify({ type: "excalidraw", elements: [shape] }));
  const { thread } = await agent.json<{ thread: string }>(["post", file, "--title", "Route"]);
  for (const [i, label] of ["Start", "Finish"].entries()) {
    if (label === "Finish") {
      await page.goto("about:blank");
      const edit = await machine.file(sessions.s1, "edit.json", JSON.stringify({ set: [{ id: shape.id, text: label }] }));
      await agent.json(["draw", thread, "1", edit]);
    }
    // Hold the picture back until the pin has been sent on the source alone.
    let release!: () => void;
    const keep = new Promise<void>((resolve) => (release = resolve));
    // Reopening can briefly show the cached first version. Its late picture
    // must not use the hold intended for the version we are about to pin.
    const pictures = `**/artifacts/${thread}/drawing/pictures`;
    await page.route(pictures, async (route) => {
      if (route.request().postDataJSON().version === i + 1) await keep;
      await route.continue();
    });
    await page.goto(`/a/${thread}`);
    const image = page.locator(".cz-pick-area img").first();
    await expect(image).toHaveAttribute("alt", label);
    await expect.poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
    await page.locator(".cz-comment:visible").click();
    const point = page.getByRole("button", { name: "Point at a spot" });
    await expect(point).toBeVisible();
    await point.click();
    await image.click();
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByRole("button", { name: "Point again" })).toBeVisible();
    await dialog.getByRole("textbox").fill("Move this");
    await dialog.getByRole("button", { name: "Send" }).click();
    await expect(dialog).toBeHidden();
    const kept = page.waitForResponse(
      (r) => r.url().endsWith(`/artifacts/${thread}/drawing/pictures`) && r.request().postDataJSON().version === i + 1,
    );
    release();
    expect((await kept).ok()).toBe(true);
    await page.unroute(pictures);
    if (i) {
      expect(await page.getByRole("tab").allTextContents()).toEqual(["Version 1", "Version 2"]);
      await page.setViewportSize({ width: 390, height: 844 });
      await page.evaluate(() => document.documentElement.style.setProperty("font-size", "200%", "important"));
      expect(await page.getByRole("tablist", { name: "Versions" }).evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
    }
  }
});
