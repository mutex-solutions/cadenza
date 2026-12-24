import { useEffect, useState } from "react";
import { canDeleteCopies, DELETE_TEXT, deleteArtifact, showDeleted } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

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
  const [withCopies, setWithCopies] = useState(false);
  const [canCopies, setCanCopies] = useState<boolean>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setTitle(t?.item.title ?? "");
    setWhy("");
    setWithCopies(false);
    setError("");
  }, [t]);
  const deleting = t?.action === "delete";
  useEffect(() => {
    setCanCopies(undefined);
    if (!deleting || !client) return;
    let current = true;
    void canDeleteCopies(client).then((can) => current && setCanCopies(can));
    return () => {
      current = false;
    };
  }, [deleting, client]);

  /** Runs what a sheet does, then says so, closes and reloads the library. */
  async function run<T>(f: () => Promise<T>, done: (out: T) => void) {
    if (!t) return;
    setBusy(true);
    setError("");
    try {
      done(await f());
      props.onClose();
      void sources.library.reload(t.source);
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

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
    void run(
      () => put(title.trim()),
      () => toast("Renamed", undo),
    );
  }
  function remove() {
    if (!t || !client) return;
    const { source, item } = t;
    void run(
      () => deleteArtifact(client, item.id, item.title, withCopies),
      (deleted) => showDeleted(deleted, toast, () => void sources.library.reload(source)),
    );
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
            t &&
            client &&
            void run(
              () => client.call("shared-report", { params: { id: t.item.id }, body: { reason: why.trim() } }),
              () => toast(S.sharing.reported),
            )
          }
          testID="report-send"
        />
      </Sheet>
      <ConfirmSheet
        visible={deleting}
        title={`Delete “${t?.item.title || "Untitled"}”?`}
        message={canCopies === false ? DELETE_TEXT.messageOnly : DELETE_TEXT.message}
        confirmLabel="Delete"
        cancelLabel="Keep it"
        danger
        busy={busy}
        error={error}
        onConfirm={remove}
        onCancel={props.onClose}
      >
        {canCopies === false ? null : (
          <CellGroup>
            <SheetItem
              kind="switch"
              label={DELETE_TEXT.copies}
              hint={DELETE_TEXT.copiesHint}
              checked={withCopies}
              disabled={busy || !canCopies}
              onPress={() => setWithCopies((on) => !on)}
              testID="delete-copies"
            />
          </CellGroup>
        )}
      </ConfirmSheet>
    </>
  );
}
