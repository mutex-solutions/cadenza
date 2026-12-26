import { useEffect, useState } from "react";
import { DELETE_TEXT, deleteArtifact, deleteMessage, isOriginal, sharedOut, showDeleted, whenServerSays } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Field } from "../../ui/Field";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { LeaveSheet } from "../shared/LeaveSheet";
import { ReportSheet } from "../shared/ReportSheet";
import { SheetItem } from "../../ui/SheetItem";

/** What a row's Rename, Delete, Report or Leave is about: the item and its source. */
export interface Managed {
  source: string;
  item: LibraryItem;
  action: "rename" | "delete" | "report" | "leave";
}

/** The Rename and Report sheets and the Delete prompt from a row's menu; the library reloads after each. */
export function ManageSheets(props: { target: Managed | null; onClose: () => void }) {
  const { sources, toast } = useShell();
  const t = props.target;
  const client = t ? sources.conns[t.source]?.client : undefined;
  const [title, setTitle] = useState("");
  const [withCopies, setWithCopies] = useState(false);
  const [canCopies, setCanCopies] = useState<boolean>();
  const [shares, setShares] = useState<{ people: number; links: number }>({ people: 0, links: 0 });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    setTitle(t?.item.title ?? "");
    setWithCopies(false);
    setError("");
  }, [t]);
  const deleting = t?.action === "delete";
  useEffect(() => {
    setCanCopies(undefined);
    return deleting && client ? whenServerSays(client, "delete-with-copies", setCanCopies) : undefined;
  }, [deleting, client]);
  // What Delete warns about beyond copies: people and share links, where the server can share the artifact itself.
  useEffect(() => {
    setShares({ people: 0, links: 0 });
    let live = true;
    if (deleting && client && t) void sharedOut(client, t.item.id).then((out) => live && setShares(out));
    return () => {
      live = false;
    };
  }, [deleting, client, t]);

  /** Runs what a sheet does, then says so and closes; `done` brings the library up to date. */
  async function run<T>(f: () => Promise<T>, done: (out: T) => void) {
    if (!t) return;
    setBusy(true);
    setError("");
    try {
      done(await f());
      props.onClose();
    } catch (e) {
      setError(errorText(e));
      if (t.action === "delete" && withCopies) void sources.library.reload(t.source);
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
      () => {
        void sources.library.reload(source);
        toast("Renamed", undo);
      },
    );
  }
  function remove() {
    if (!t || !client) return;
    const { source, item } = t;
    void run(
      () => deleteArtifact(client, item.id, item.title, withCopies),
      (deleted) => {
        sources.library.removed(source, item.id);
        showDeleted(deleted, toast, () => sources.library.returned(source, item.id));
      },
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
      <ReportSheet client={client} copy={t?.action === "report" ? { id: t.item.id, title: t.item.title } : null} onClose={props.onClose} />
      <LeaveSheet
        source={t?.source ?? ""}
        artifact={
          t?.action === "leave" && isOriginal(t.item) ? { id: t.item.id, title: t.item.title, role: t.item.role, owner: t.item.from } : null
        }
        onClose={props.onClose}
      />
      <ConfirmSheet
        visible={deleting}
        title={`Delete “${t?.item.title || "Untitled"}”?`}
        message={deleteMessage(canCopies, shares.people, shares.links)}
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
