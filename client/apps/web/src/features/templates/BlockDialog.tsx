// Hold the version and insertion point chosen at opening, even if a newer post arrives.
import { S } from "@cadenza/strings";
import { useState } from "react";
import type { CatalogEntry, FileRef, PostView } from "@cadenza/app-transport/api";
import { Dialog } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Catalog } from "./Catalog.tsx";
import { entryName, partName, plainName } from "@cadenza/app-state";
import { errorLine } from "@cadenza/app-transport";
import { builtIn } from "./catalog.ts";
import { filled, refill, type Part } from "./refill.ts";
import { type Definition, type Field, type Values, fieldsFor, dataFor, complete } from "./fields.ts";
import { FieldInput } from "./FieldInput.tsx";
import "./templates.css";
const words = S.templates;
const titleOf = (part: Part) => part.label || plainName(partName(part));
export type Target =
  | { insert: (file: FileRef, label: string) => void; /** Once the dialog is gone: takes the focus. */ inserted?: () => void }
  | { id: string; post: PostView; refresh: () => void };

export default function BlockDialog({ target, close }: { target: Target; close: () => void }) {
  const note = "insert" in target;
  const { client } = useServices();
  const [at, place] = useState<number | undefined>(note ? 0 : undefined);
  const [selected, set] = useState<{ entry: CatalogEntry; fields: Field[]; changing?: Part }>();
  const [values, edit] = useState<Values>({});
  const [error, fail] = useState("");
  const [busy, lock] = useState(false);
  const [pending, upload] = useState(0);
  const parts = note ? [] : ((target.post.attachments[0]?.data as { slots?: Part[] })?.slots ?? []);
  async function pick(name: string, changing?: Part) {
    if (busy) return;
    lock(true);
    fail("");
    try {
      const used = changing && filled(changing);
      const item = await client.call("catalog-item", {
        params: { kind: "block", name },
        query: used ? { version: used.version } : undefined,
      });
      if (used) {
        const def = (
          item.entry.version === used.version ? item.definition : item.versions.find((v) => v.version === used.version)?.definition
        ) as Definition | undefined;
        if (!def?.fields) throw Error("This version isn't available.");
        set({ entry: item.entry, fields: def.fields, changing });
        edit(used.data as Values);
      } else {
        set({ entry: item.entry, fields: await fieldsFor(client, item) });
        edit({});
      }
    } catch (e) {
      fail(errorLine(e));
    } finally {
      lock(false);
    }
  }
  async function submit() {
    if (!selected || (!selected.changing && at === undefined) || busy || pending) return;
    lock(true);
    fail("");
    try {
      const { entry, fields } = selected;
      const result = dataFor(fields, values);
      const data = builtIn(entry) ? result.value : result;
      if (note) {
        const file = await client.call("block-fill", { params: { name: entry.name }, body: { data } });
        target.insert(file, entryName(entry));
      } else {
        await client.call("page-save", {
          params: { id: target.id },
          body: {
            base_version: target.post.seq,
            ...(selected.changing
              ? { data: refill(target.post.attachments[0]?.template, parts, selected.changing, data) }
              : { add: { at: at ?? 0, block: entry.name, data } }),
          },
        });
        target.refresh();
      }
      close();
    } catch (e) {
      fail(errorLine(e));
      lock(false);
    }
  }
  const back = () => {
    if (busy || pending) return;
    fail("");
    if (selected) set(undefined);
    else place(undefined);
  };
  return (
    <Dialog
      title={selected ? entryName(selected.entry) : at === undefined ? "Edit" : words.add}
      onClose={() => {
        if (!busy && !pending) close();
      }}
      onBack={selected || (!note && at !== undefined) ? back : undefined}
      className="tpl-dialog"
    >
      <div className="tpl">
        {error && <p role="alert">{error}</p>}
        {!selected && at === undefined ? (
          <>
            <p className="note">{words.newVersion}</p>
            {[...parts, null].map((part, i) => (
              <div key={part?.name ?? "end"}>
                <button className="link here" aria-label={words.here} onClick={() => place(i)}>
                  ＋
                </button>
                {part && (
                  <div className="part">
                    {titleOf(part)}
                    {!part.added && filled(part) && !note && target.post.attachments[0]?.template !== "@pages" && (
                      <button
                        type="button"
                        className="link"
                        aria-label={`Edit ${titleOf(part)}`}
                        disabled={busy}
                        onClick={() => void pick(filled(part)?.name ?? "", part)}
                      >
                        Edit
                      </button>
                    )}
                  </div>
                )}
              </div>
            ))}
          </>
        ) : !selected ? (
          <Catalog pick browse customOnly={note} onPick={(entry) => void pick(entry.name)} />
        ) : (
          <form
            onSubmit={(e) => {
              e.preventDefault();
              void submit();
            }}
          >
            <fieldset disabled={busy || !!pending}>
              {selected.fields.map((field) => (
                <FieldInput
                  key={field.name}
                  field={field}
                  value={values[field.name]}
                  change={(v) => edit((prev) => ({ ...prev, [field.name]: v }))}
                  busy={(delta) => upload((n) => n + delta)}
                />
              ))}
              <div className="foot">
                <button className="btn pri" disabled={!complete(selected.fields, values)}>
                  {note ? words.insert : words.saveVersion}
                </button>
              </div>
            </fieldset>
          </form>
        )}
      </div>
    </Dialog>
  );
}
