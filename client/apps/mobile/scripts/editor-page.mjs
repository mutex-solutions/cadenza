// Copies the note editor's page into the app: assets/note/editor.html. The page is one HTML file built by
// @cadenza/note-editor; as a file of the app it travels inside the app and its updates, opens without a network,
// and stays out of the app's own code, which has a size budget.
// Run `pnpm --filter @cadenza/mobile editor-page` after a change to the editor and commit the result.
// `--check` fails when the committed file is not what the editor builds now.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const html = readFileSync(join(root, "../../packages/note-editor/dist/phone/note-editor.html"), "utf8");
const out = join(root, "assets/note/editor.html");
if (process.argv.includes("--check")) {
  if (readFileSync(out, "utf8") !== html) {
    console.error("assets/note/editor.html is not the editor's page as built now. Run: pnpm --filter @cadenza/mobile editor-page");
    process.exit(1);
  }
} else {
  mkdirSync(dirname(out), { recursive: true });
  writeFileSync(out, html);
  console.log(`assets/note/editor.html: ${(html.length / 1024).toFixed(0)} KB`);
}
