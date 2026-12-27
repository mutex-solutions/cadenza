// The web note toolbar on a touch screen, including when no keyboard is open.
import { canvasText } from "../src/canvas.ts";
import { expect, test } from "../src/fixtures.ts";

test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

test("a tap undoes and redoes a deletion after an HTML-only paste", async ({ app, page }) => {
  await app.gotoLibrary();
  await app.add("New canvas");
  const text = canvasText(page);
  const tools = page.getByRole("toolbar", { name: "Insert" });
  const button = (name: string) => tools.getByRole("button", { name, exact: true });
  const undo = button("Undo");
  const redo = button("Redo");
  await expect(undo).toBeDisabled();
  await expect(redo).toBeDisabled();
  for (const name of ["Undo", "Redo", "Picture", "New drawing", "Checklist", "Table", "Find"]) {
    await expect(button(name)).toBeInViewport({ ratio: 1 });
  }
  expect(await tools.evaluate((el) => el.scrollWidth - el.clientWidth)).toBe(0);
  await text.tap();
  await text.evaluate((el) => {
    const clipboardData = new DataTransfer();
    clipboardData.setData("text/html", "<p>Shopping</p><p>Tea<br>Milk</p>");
    el.dispatchEvent(new ClipboardEvent("paste", { clipboardData, bubbles: true, cancelable: true }));
  });
  await expect(text).toContainText("Milk");
  await page.keyboard.press("Backspace");
  await expect(text).not.toContainText("Milk");
  await undo.tap();
  await expect(text).toContainText("Milk");
  await redo.tap();
  await expect(text).toContainText("Mil");
  await expect(text).not.toContainText("Milk");
  await expect(redo).toBeDisabled();
});
