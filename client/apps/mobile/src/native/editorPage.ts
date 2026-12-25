// The note editor's page, a file of the app (assets/note/editor.html), as text for the WebView.
import { Asset } from "expo-asset";
import { File } from "expo-file-system";

let read: Promise<string> | undefined;

/** The page, read once. A failed read is tried again on the next call. */
export function editorPage(): Promise<string> {
  read ??= (async () => {
    // eslint-disable-next-line @typescript-eslint/no-require-imports -- the bundler takes a file of the app only through require
    const asset = await Asset.fromModule(require("../../assets/note/editor.html")).downloadAsync();
    return new File(asset.localUri ?? asset.uri).text();
  })().catch((e: unknown) => {
    read = undefined;
    throw e;
  });
  return read;
}
