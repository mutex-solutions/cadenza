import { useEffect, useState } from "react";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/** What a row's Rename, Delete or Report is about: the item and its source. */
export interface Managed {
  source: string;
  item: LibraryItem;
  action: "rename" | "delete" | "report";
}

/** The Rename and Report sheets and the Delete prompt from a row's menu; the library reloads after each. */
export function ManageSheets(props: { target: Managed | null; onClose: () => void }) {
  const { sources, toast } = useShell();
  const t = props.target;
  const client = t ? sources.conns[t.source]?.client : undefined;
  const [title, setTitle] = useState("");
  const [why, setWhy] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setTitle(t?.item.title ?? "");
    setWhy("");
    setError("");
  }, [t]);

  async function run(f: () => Promise<unknown>, done: string, undo?: () => void) {
    if (!t) return;
    setBusy(true);
    setError("");
    try {
      await f();
      toast(done, undo);
      props.onClose();
      void sources.library.reload(t.source);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const id = t?.item.id ?? "";
  function rename() {
    if (!t || !client) return;
    const { source, item } = t;
    const put = (name: string) => client.call("artifact-rename", { params: { id: item.id }, body: { title: name } });
    // The server takes no empty name, so an artifact that had none can't go back to it.
    const undo = item.title
      ? () =>
          void put(item.title).then(
            () => sources.library.reload(source),
            (e: unknown) => toast(errorText(e)),
          )
      : undefined;
    void run(() => put(title.trim()), "Renamed", undo);
  }
  return (
    <>
      <Sheet visible={t?.action === "rename"} title="Rename" onClose={props.onClose} testID="rename-sheet">
        <Field label="Name" value={title} onChangeText={setTitle} autoCorrect={false} testID="rename-title" />
        {error ? <Note tone="error">{error}</Note> : null}
        <Button
          title="Save"
          kind="primary"
          busy={busy}
          disabled={!title.trim() || title.trim() === t?.item.title || !client}
          onPress={rename}
          testID="rename-save"
        />
      </Sheet>
      <Sheet
        visible={t?.action === "report"}
        title={`Report “${t?.item.title || "Untitled"}”?`}
        onClose={props.onClose}
        testID="report-sheet"
      >
        <Note>{S.sharing.reportHow}</Note>
        <Field label={S.sharing.reportWhy} value={why} onChangeText={setWhy} maxLength={1000} multiline testID="report-why" />
        {error ? <Note tone="error">{error}</Note> : null}
        <Button
          title={S.sharing.report}
          kind="primary"
          busy={busy}
          disabled={!client}
          onPress={() =>
            client && void run(() => client.call("shared-report", { params: { id }, body: { reason: why.trim() } }), S.sharing.reported)
          }
          testID="report-send"
        />
      </Sheet>
      <ConfirmSheet
        visible={t?.action === "delete"}
        title={`Delete “${t?.item.title || "Untitled"}”?`}
        message="It's gone everywhere at once: agents can't read it, and its content and files are removed for good after 7 days. Public copies stay until you remove them, in Share now or in Settings → Sharing later."
        confirmLabel="Delete"
        cancelLabel="Keep it"
        danger
        busy={busy}
        error={error}
        onConfirm={() => client && void run(() => client.call("artifact-delete", { params: { id } }), "Deleted")}
        onCancel={props.onClose}
      />
    </>
  );
}
