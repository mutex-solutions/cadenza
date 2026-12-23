import { useEffect, useState } from "react";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";

/** What a row's Rename or Delete is about: the item and its source. */
export interface Managed {
  source: string;
  item: LibraryItem;
  action: "rename" | "delete";
}

/** The Rename sheet and Delete prompt from a row's menu; the library reloads after either. */
export function ManageSheets(props: { target: Managed | null; onClose: () => void }) {
  const { sources, toast } = useShell();
  const t = props.target;
  const client = t ? sources.conns[t.source]?.client : undefined;
  const [title, setTitle] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setTitle(t?.item.title ?? "");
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
