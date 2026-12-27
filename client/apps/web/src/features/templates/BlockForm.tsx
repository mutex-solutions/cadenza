// The fields of one block: a new one for a note or a page, or a part of a page to correct.
import { S } from "@cadenza/strings";
import { useEffect, useState } from "react";
import { ApiError, errorLine } from "@cadenza/app-transport";
import type { PostView, ThreadView } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { complete, dataFor, type Field, type Values } from "./fields.ts";
import { HOME } from "../../app/unsentWords.ts";
import { keptForm } from "./keptForm.ts";
import { FieldInput } from "./FieldInput.tsx";
import { Newer } from "./Newer.tsx";
import { partsOf, refill, templateOf, type Part, type Target } from "./refill.ts";
const words = S.templates;

export interface Chosen {
  /** The block's name, for the server. */
  block: string;
  title: string;
  fields: Field[];
  /** The block takes one value of its own, not named fields. */
  bare: boolean;
  first: Values;
  /** The part of the page that is corrected; without one the block is added. */
  changing?: Part;
}

export function BlockForm({
  chosen,
  target,
  at,
  busy,
  hold,
  close,
}: {
  chosen: Chosen;
  target: Target;
  at: number;
  busy: boolean;
  /** Something is on its way (1) or over (-1): the dialog stays meanwhile. */
  hold: (delta: number) => void;
  close: () => void;
}) {
  const { client, source } = useServices();
  const { fields, block, changing, first } = chosen;
  const note = "insert" in target;
  const was = changing && JSON.stringify(changing.value);
  const [kept] = useState(() =>
    keptForm(source?.id ?? HOME, `${target.id ?? "new"}/${changing ? `part/${changing.name}` : `add/${block}`}`),
  );
  const [before, start] = useState(() => kept.read(fields));
  const [values, edit] = useState<Values>(before?.values ?? first);
  const [error, fail] = useState("");
  const [newer, meet] = useState<ThreadView>();
  useEffect(() => {
    if (values !== first && values !== before?.values) kept.keep({ values, was: before?.was ?? was });
  }, [kept, values, first, before, was]);
  // Kept from a time when this part said something else: somebody has changed it since.
  const stale = !note && before?.was !== undefined && before.was !== was;
  useEffect(() => {
    if (stale && target.id) void client.call("thread-view", { params: { id: target.id } }).then(meet, (e) => fail(errorLine(e)));
  }, [client, stale, target.id]);
  const done = () => {
    kept.clear();
    close();
  };
  /** Where the block goes on a newer version: before the part it was put before. */
  function placeOn(post: PostView, old: PostView) {
    const next = partsOf(old)[at]?.name;
    const parts = partsOf(post);
    const there = parts.findIndex((p) => p.name === next);
    return there < 0 ? parts.length : there;
  }
  /** Saves on top of the version the form was opened on, or of the newer one it was chosen over. */
  async function submit(over?: PostView) {
    if (busy) return;
    hold(1);
    fail("");
    try {
      const all = dataFor(fields, values);
      const data = chosen.bare ? all.value : all;
      if ("insert" in target) {
        const file = await client.call("block-fill", { params: { name: block }, body: { data } });
        target.insert(file, chosen.title);
      } else {
        const { id, post } = target;
        const base = over ?? post;
        if (changing && templateOf(base) !== templateOf(post)) return fail(words.otherTemplate);
        try {
          await client.call("page-save", {
            params: { id },
            body: {
              base_version: base.seq,
              ...(changing ? { data: refill(base, changing, data) } : { add: { at: placeOn(base, post), block, data } }),
            },
          });
        } catch (e) {
          if (!(e instanceof ApiError && e.kind === "conflict")) throw e;
          const view = await client.call("thread-view", { params: { id } });
          // Refused for another reason, e.g. an agent holds the page.
          if (view.posts.at(-1)?.seq === base.seq) throw e;
          return meet(view);
        }
        target.refresh();
      }
      done();
    } catch (e) {
      fail(errorLine(e));
    } finally {
      hold(-1);
    }
  }
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      {error && <p role="alert">{error}</p>}
      {newer && !note && (
        <Newer
          id={target.id}
          view={newer}
          keep={(newest) => void submit(newest)}
          use={() => {
            target.refresh();
            done();
          }}
        />
      )}
      {before && (
        <p className="note">
          {words.kept}{" "}
          <button
            type="button"
            className="link"
            disabled={busy}
            onClick={() => {
              kept.clear();
              start(undefined);
              meet(undefined);
              edit(first);
            }}
          >
            {changing ? words.startSaved : words.startEmpty}
          </button>
        </p>
      )}
      <fieldset disabled={busy} key={before ? "kept" : "new"}>
        {fields.map((field) => (
          <FieldInput
            key={field.name}
            field={field}
            value={values[field.name]}
            change={(v) => edit((prev) => ({ ...prev, [field.name]: v }))}
            busy={hold}
          />
        ))}
        <div className="foot">
          {!newer && (
            <button className="btn pri" disabled={!complete(fields, values) || (stale && !error)}>
              {note ? words.insert : words.saveVersion}
            </button>
          )}
        </div>
      </fieldset>
    </form>
  );
}
