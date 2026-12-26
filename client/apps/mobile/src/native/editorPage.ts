// The note editor's page, a file of the app (assets/note/editor.html), as text for the WebView.
import { assetText } from "./assetText";

let read: Promise<string> | undefined;

/** The page, read once. A failed read is tried again on the next call. */
export function editorPage(): Promise<string> {
  // eslint-disable-next-line @typescript-eslint/no-require-imports -- the bundler takes a file of the app only through require
  read ??= assetText(require("../../assets/note/editor.html")).catch((e: unknown) => {
    read = undefined;
    throw e;
  });
  return read;
}
