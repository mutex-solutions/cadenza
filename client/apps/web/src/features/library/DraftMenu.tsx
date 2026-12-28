/** The ⋯ menu of a draft's row: what a canvas without a version can do. Share, Archive and the rest come with its first version. */
import { errorLine, PlainError } from "@cadenza/app-transport";
import { useState, type FormEvent } from "react";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { deleteDraft, draftRowText, renameDraft, showDeleted } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Button, Confirm, Dialog, ErrorText, Icon, Menu, MenuItem, TextField, useAction } from "@cadenza/ui-web";
import { draftsChanged } from "../../app/drafts.ts";
import { unsentNotes } from "../../app/keptNotes.ts";
import { useServices } from "../../app/services.tsx";
import { HOME } from "../../app/unsentWords.ts";

/** draft: the row as listed; title: what it shows. */
export function DraftMenu({ draft, title }: { draft: DraftSummary; title: string }) {
  const { client, toaster, source } = useServices();
  const [doing, setDoing] = useState<"rename" | "delete">();
  const done = () => setDoing(undefined);
  /** Not while this browser still has words for it: sent later, they would bring it back, or its old name. */
  const run = async <T,>(f: () => Promise<T>): Promise<T> => {
    if (unsentNotes(source?.id ?? HOME).some(({ entry }) => entry.note === `d:${draft.id}`)) throw new PlainError(draftRowText.written);
    // Also after a refusal: the row may be out of date.
    return f().finally(draftsChanged);
  };
  const say = (text: string, undo?: () => void) => toaster.show(text, undo);
  const rename = async (name: string) => {
    const named = await run(() => renameDraft(client, draft, name));
    done();
    const failed = (e: unknown) => say(errorLine(e));
    say("Renamed", () => void run(() => renameDraft(client, named, draft.title)).catch(failed));
  };
  const remove = async () => showDeleted(await run(() => deleteDraft(client, { ...draft, title })), say, draftsChanged);
  return (
    <>
      <Menu label={S.libraryLater.rowMenu(title)} button={<Icon name="more" />} buttonClass="ibtn row-more" tabIndex={-1}>
        {(close) => {
          const pick = (what: typeof doing) => () => {
            close();
            setDoing(what);
          };
          return (
            <>
              <p className="lbl row-title" aria-hidden="true">
                {title}
              </p>
              <MenuItem hotkey="r" icon={<Icon name="pencil" size={15} />} onSelect={pick("rename")}>
                {S.menu.rename}
              </MenuItem>
              <MenuItem hotkey="d" danger icon={<Icon name="bin" size={15} />} onSelect={pick("delete")}>
                {S.menu.delete}
              </MenuItem>
            </>
          );
        }}
      </Menu>
      {doing === "rename" && <Rename name={draft.title} onRename={rename} onClose={done} />}
      {doing === "delete" && (
        <Confirm
          title={draftRowText.deleteTitle(title)}
          confirmLabel={S.menu.delete}
          cancelLabel="Keep it"
          danger
          onConfirm={remove}
          onClose={done}
        >
          {draftRowText.deleteMessage}
        </Confirm>
      )}
    </>
  );
}

function Rename({ name, onRename, onClose }: { name: string; onRename: (name: string) => Promise<void>; onClose: () => void }) {
  const [value, setValue] = useState(name);
  const save = useAction(onRename);
  const ok = !!value.trim() && value.trim() !== name;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ok && !save.busy) void save.run(value.trim());
  };
  return (
    <Dialog title={S.menu.rename} onClose={onClose}>
      <form onSubmit={submit}>
        <TextField label="Name" value={value} maxLength={200} onChange={(e) => setValue(e.target.value)} />
        <ErrorText error={save.error} />
        <div className="dlg-actions">
          <Button type="submit" variant="pri" disabled={!ok} busy={save.busy}>
            Save
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
