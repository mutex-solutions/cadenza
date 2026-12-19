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

/**
 * The mock's Rename sheet (your uploads and canvases) and Delete prompt
 * (yours or an agent's: gone everywhere at once), from a row's menu. The
 * library reloads after either.
 */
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

  async function run(f: () => Promise<unknown>, done: string) {
    if (!t) return;
    setBusy(true);
    setError("");
    try {
      await f();
      toast(done);
      props.onClose();
      void sources.library.reload(t.source);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  const id = t?.item.id ?? "";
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
          onPress={() =>
            client && void run(() => client.call("artifact-rename", { params: { id }, body: { title: title.trim() } }), "Renamed")
          }
          testID="rename-save"
        />
      </Sheet>
      <ConfirmSheet
        visible={t?.action === "delete"}
        title={`Delete “${t?.item.title || "Untitled"}”?`}
        message="It's gone everywhere at once: agents can't read it, and its content and files are removed for good after 7 days. Public copies on share hosts stay until you remove them in Share."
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
