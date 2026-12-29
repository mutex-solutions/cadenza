// Share → Send a copy takes several people: typed, pasted, sent with one press, and nobody twice.
import type { Page } from "@playwright/test";
import { makeCanvas } from "../src/canvas.ts";
import { expect, peopleTest as test, type Cadenza } from "../src/fixtures.ts";
import type { App } from "../src/app.ts";
import { axeProblems } from "../src/ui/axe.ts";
import { allowClipboard } from "../src/clipboard.ts";

// Requests must reach page.route, not the service worker.
test.use({ serviceWorkers: "block" });

/** Share, open on a canvas of its own: a person gets one copy of each. */
async function share(app: App, page: Page, { owner }: Cadenza, title: string) {
  const id = await makeCanvas(owner.client, title, `# ${title}`);
  await page.goto(`/a/${id}`);
  await app.moreMenu("Share");
  await app.share.getByRole("radio", { name: "Send a copy" }).click();
  const dialog = app.share;
  const to = dialog.getByRole("combobox", { name: "Email or @name" });
  await expect(to).toBeVisible();
  const boxes = dialog.getByRole("list", { name: "People added" }).getByRole("listitem");
  /** The row that leads to the copies, once there are any. */
  const sent = dialog.getByRole("button", { name: /^Copies sent/ });
  const copies = dialog.getByRole("list", { name: "Copies people have" }).getByRole("listitem");
  return { id, dialog, to, boxes, sent, copies };
}

/** Pastes as the browser does it. */
async function paste(page: Page, text: string) {
  await allowClipboard(page.context());
  await page.evaluate((t) => navigator.clipboard.writeText(t), text);
  await page.keyboard.press("ControlOrMeta+v");
}

test("a pasted column and a typed handle go out with the keyboard alone; what is wrong stays", async ({ app, page, cadenza }) => {
  const { dialog, to, boxes, sent, copies } = await share(app, page, cadenza, "Send to many");
  await to.focus();
  await paste(page, "first@else.example\nMai Tran <mai@acme.dev>\nFIRST@else.example\nnot-an@address\n");
  await expect(boxes).toHaveCount(3);
  await expect(boxes.nth(2)).toContainText("Not an @name or email.");
  await page.keyboard.type("alex,second@else.example");
  await expect(dialog.getByRole("button", { name: "Send to 4" })).toBeEnabled();
  await page.keyboard.press("Enter");
  await expect(to).toHaveValue("");
  await expect(sent).toHaveCount(0);
  await page.keyboard.press("Enter");
  await expect(sent).toContainText("To 4 people");
  await expect(boxes).toHaveCount(1);
  await expect(to).toBeFocused();
  await page.keyboard.press("Backspace");
  await expect(boxes).toHaveCount(0);
  await sent.click();
  await expect(copies).toHaveCount(4);
  await expect(copies.filter({ hasText: "first@else.example" })).toContainText("Invited");
  await expect(copies.filter({ hasText: "@alex" })).toContainText("Invited");
});

test("a send whose answer was lost is sent again to nobody twice", async ({ app, page, cadenza }) => {
  const { dialog, to, boxes, sent, copies } = await share(app, page, cadenza, "Lost answer to many");
  let lose = true;
  await page.route("**/api/v1/artifacts/*/send", async (route) => {
    const lost = lose && route.request().postDataJSON().to === "@mai";
    if (lost) lose = false;
    // It reaches the server either way.
    const response = await route.fetch();
    await (lost ? route.abort() : route.fulfill({ response }));
  });
  await to.fill("@alex, @mai, late@else.example,");
  await dialog.getByRole("button", { name: "Send to 3" }).click();
  await expect(dialog.getByRole("alert")).toHaveText(
    "Not sent to late@else.example. It may have reached @mai. Press Send again: no one gets it twice.",
  );
  await expect(boxes.first()).toContainText("Press Send again: no one gets it twice.");
  await dialog.getByRole("button", { name: "Send to 2" }).click();
  await expect(boxes).toHaveCount(0);
  await expect(dialog.getByRole("alert")).toHaveCount(0);
  await sent.click();
  await expect(copies).toHaveCount(3);
});

for (const colorScheme of ["light", "dark"] as const)
  test(`boxes, reasons and the limit have no accessibility problems, ${colorScheme}`, async ({ app, page, cadenza }) => {
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    await page.route("**/copies", async (route) => {
      const response = await route.fetch();
      await route.fulfill({ response, json: { ...(await response.json()), left: { copies: 1, invites: 0 } } });
    });
    const { dialog, to } = await share(app, page, cadenza, `Boxes ${colorScheme}`);
    await to.fill("@alex, someone@else.example, not-an@address,");
    await expect(dialog.getByText("You can send 1 more this hour. The rest stay here.")).toBeVisible();
    expect(await axeProblems(page)).toEqual([]);
  });

test("at 390 px with text at 200 %, long addresses break and nothing runs off the screen", async ({ app, page, cadenza }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const { dialog, to } = await share(app, page, cadenza, "Large boxes");
  await page.evaluate(() => document.documentElement.style.setProperty("font-size", "32px", "important"));
  await to.fill(`${"long".repeat(12)}@else.example, @alex, wrong@,`);
  const wide = await dialog.evaluate((el) => {
    const edge = el.getBoundingClientRect().right;
    return Array.from(el.querySelectorAll(".people *, .share-two > *"))
      .filter((x) => !x.closest(".sr-only, svg") && x.getBoundingClientRect().right > edge)
      .map((x) => x.outerHTML.slice(0, 80));
  });
  expect(wide).toEqual([]);
  const field = (await dialog.locator(".people-box").boundingBox())!;
  const send = (await dialog.getByRole("button", { name: "Send to 2" }).boundingBox())!;
  expect([send.x, send.width].map(Math.round)).toEqual([field.x, field.width].map(Math.round));
  for (const button of await dialog.getByRole("button", { name: /^Remove / }).all()) {
    const box = await button.boundingBox();
    expect(Math.min(box!.width, box!.height)).toBeGreaterThanOrEqual(24);
  }
});

test("a list pasted over selected text replaces it, and holding Enter adds without sending", async ({ app, page, cadenza }) => {
  const { to, boxes, sent } = await share(app, page, cadenza, "Replace and hold");
  await to.fill("@alex");
  await to.selectText();
  await paste(page, "@mai, @bao");
  await expect(boxes).toHaveText(["@mai", "@bao"]);
  const sends: string[] = [];
  page.on("request", (r) => void (r.url().endsWith("/send") && sends.push(r.url())));
  await page.keyboard.type("@alex");
  await page.keyboard.down("Enter");
  await page.keyboard.down("Enter");
  await page.keyboard.up("Enter");
  await expect(boxes).toHaveCount(3);
  await expect(sent).toHaveCount(0);
  expect(sends).toEqual([]);
});

test("at 1440 px Send keeps its height beside several rows", async ({ app, page, cadenza }) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  const { dialog, to, boxes } = await share(app, page, cadenza, "Button height");
  const send = dialog.getByRole("button", { name: /^Send( to \d+)?$/ });
  const before = (await send.boundingBox())!.height;
  await to.fill("@alex, wrong@, another@, bad@,");
  await expect(boxes).toHaveCount(4);
  expect((await send.boundingBox())!.height).toBeLessThanOrEqual(before + 1);
});

for (const width of [390, 1280])
  test(`at ${width} px Send stays in its place under the field, and both keep their width`, async ({ app, page, cadenza }) => {
    await page.setViewportSize({ width, height: 844 });
    const { dialog, to, boxes } = await share(app, page, cadenza, `Steady ${width}`);
    const send = dialog.getByRole("button", { name: "Send to 13" });
    // The dialog slides in; it is measured where it comes to rest.
    await dialog.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished)));
    // Both at once, and nothing that depends on how far the dialog is scrolled. Whom the server offers opens between them.
    const place = () =>
      dialog.locator(".share-give").evaluate((form) => {
        const [field, button] = [".people-box", ".share-two > .btn"].map((q) => form.querySelector(q)!.getBoundingClientRect()) as [
          DOMRect,
          DOMRect,
        ];
        return [field.x, field.width, button.x, button.width, button.top > field.bottom].map(Number).map(Math.round);
      });
    const empty = await place();
    await to.fill("@alex,");
    await expect(boxes).toHaveCount(1);
    expect(await place()).toEqual(empty);
    await to.fill(Array.from({ length: 12 }, (_, i) => `p${i}@else.example,`).join(" "));
    await expect(send).toBeVisible();
    expect(await place()).toEqual(empty);
  });

for (const width of [390, 1280])
  test(`at ${width} px a long pasted list cuts no box, and the place to type and Send are in view`, async ({ app, page, cadenza }) => {
    await page.setViewportSize({ width, height: 844 });
    const { dialog, to, boxes } = await share(app, page, cadenza, `Long list ${width}`);
    await to.focus();
    await paste(page, Array.from({ length: 40 }, (_, i) => `somebody${i}@else.example`).join("\n"));
    await expect(boxes).toHaveCount(40);
    await expect(to).toBeInViewport({ ratio: 1 });
    await expect(dialog.getByRole("button", { name: "Send to 40" })).toBeInViewport({ ratio: 0.99 });
    // The field doesn't scroll by itself, so nothing in it is cut or painted over its ring.
    expect(await dialog.locator(".people-box").evaluate((el) => el.scrollHeight - el.clientHeight)).toBeLessThanOrEqual(0);
  });
