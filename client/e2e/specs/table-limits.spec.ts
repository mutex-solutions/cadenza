// What the preview of a table file says it leaves out, in each engine.
import { uploadFiles } from "@cadenza/app-transport";
import { expect, test } from "../src/fixtures.ts";

test("a preview of a CSV file says which rows and columns it leaves out", async ({ page, cadenza }) => {
  const { client } = cadenza.owner;
  const name = "wide-and-long.csv";
  const line = Array.from({ length: 40 }, (_, i) => `c${i}`).join(",");
  const files = await uploadFiles(client, [{ name, data: new Blob([`${line}\n`.repeat(121)]), type: "application/octet-stream" }]);
  const { artifact_id } = await client.call("artifact-upload", { body: { title: name, files } });
  await page.goto(`/a/${artifact_id}`);
  await expect(page.locator(".cz-table-file .cz-note")).toHaveText("The first 100 rows and 30 columns. Download the file for the rest.");
  await expect(page.locator(".cz-table th")).toHaveCount(30);
});
