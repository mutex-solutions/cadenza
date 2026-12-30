// The phone's page when the server refuses the viewer, or a part of it, for a while: the page asks again when the app
// says so (useViewerAgain), and what is on it already stays.
import { expect, test } from "@playwright/test";
import { file, Phone, SIZES } from "./phone.ts";

test("a viewer refused twice is there at the next question, and its message goes", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  phone.refuses["viewer.js"] = 2;
  await phone.open([{ file: file(2, "notes.txt", "text/plain") }], "<p>The first cut</p>");
  const message = phone.web.getByText("Couldn't load the viewer from the server.");
  await expect(message).toBeVisible();
  await expect.poll(() => phone.refusals).toBe(1);
  await phone.call("again");
  await expect.poll(() => phone.refusals).toBe(2);
  await expect(message).toBeVisible();
  await phone.call("again");
  await expect(phone.web.getByText("The first cut")).toBeVisible();
  await expect(phone.web.locator("#posts")).toContainText("line 399");
  await expect(message).toHaveCount(0);
  expect(phone.refusals).toBe(2);
});

test("a diagram whose part was refused twice is drawn at the next question, in the same post", async ({ page }) => {
  const phone = new Phone(page, SIZES.phone);
  phone.keepsParts = false;
  phone.refuses["viewer-diagram.js"] = 2;
  const slot = { name: "flow", label: "Flow", block: "diagram", value: { mermaid: "flowchart LR\n  A[Plan] --> B[Ship]" } };
  await phone.open([{ index: 0, data: { slots: [slot] } }], "<p>The first cut</p>");
  const note = phone.web.getByText("Couldn't draw the diagram; showing its source.");
  await expect(note).toBeVisible();
  // A post drawn anew would lose this mark, as it would lose what the reader opened.
  const same = phone.web.locator(".cz-host-summary[data-same]");
  await phone.web.locator(".cz-host-summary").evaluate((el) => el.setAttribute("data-same", ""));
  await expect.poll(() => phone.refusals).toBe(1);
  await phone.call("again");
  await expect.poll(() => phone.refusals).toBe(2);
  await expect(note).toBeVisible();
  await phone.call("again");
  await expect(phone.web.locator(".cz-diagram-canvas svg")).toBeVisible();
  await expect(note).toHaveCount(0);
  await expect(same).toBeVisible();
  expect(phone.refuses["viewer-diagram.js"]).toBe(0);
});
