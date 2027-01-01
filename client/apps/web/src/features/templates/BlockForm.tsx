// The fields of one block: a new one for a note or a page, or a part of a page to correct.
import { S } from "@cadenza/strings";
import { useEffect, useRef, useState } from "react";
import { ApiError, errorLine } from "@cadenza/app-transport";
import type { PostView, ThreadView } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { complete, dataFor, valueOf, type Field, type Values } from "./fields.ts";
import type { KeptForm } from "./keptForm.ts";
import { newId, plainly } from "./keptPlace.ts";
import { FieldInput } from "./FieldInput.tsx";
import { Newer } from "./Newer.tsx";
import { partsOf, refill, templateOf, type Part, type Target } from "./refill.ts";
const words = S.templates;

export interface Choice {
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
export interface Chosen extends Choice {
  /** Where what is filled in is kept until it is saved. */
  kept: KeptForm;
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
  const { client } = useServices();
  const { fields, block, changing, first, kept } = chosen;
  const note = "insert" in target;
  const was = changing && JSON.stringify(changing.value);
  useEffect(() => {
    void kept.back();
    return () => kept.leave();
  }, [kept]);
  const [before, start] = useState(() => kept.read(fields));
  const [values, edit] = useState<Values>(before?.values ?? first);
  const [error, fail] = useState("");
  const [newer, meet] = useState<ThreadView>();
  // One id for all that is saved from this form: its own earlier try is then not somebody else's version.
  const [retry, another] = useState(() => before?.retry ?? newId());
  const [tried, remember] = useState(before?.tried);
  const held = useRef(false);
  useEffect(() => {
    if (!held.current && values === (before?.values ?? first) && tried === before?.tried) return;
    held.current = true;
    kept.keep({ values, was: before?.was ?? was, ...(tried && { retry, tried }) });
  }, [kept, values, first, before, was, retry, tried]);
  // Kept from a time when this part said something else: somebody has changed it since.
  // An earlier version of the app kept that with plain numbers.
  const stale = !note && !tried && before?.was !== undefined && before.was !== was && !(was && before.was === plainly(was));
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
        const sent = over ? undefined : tried;
        let base = over ?? post;
        if (sent && sent.base !== post.seq) {
          const { posts } = await client.call("thread-view", { params: { id } });
          base = posts.find((p) => p.seq === sent.base) ?? post;
        }
        const place = sent?.base === base.seq ? sent.at : placeOn(base, post);
        if (changing && templateOf(base) !== templateOf(post)) return fail(words.otherTemplate);
        remember({ base: base.seq, at: place });
        try {
          await client.call("page-save", {
            params: { id },
            body: {
              save_id: retry,
              base_version: base.seq,
              ...(changing ? { data: refill(base, changing, data) } : { add: { at: place, block, data } }),
            },
          });
        } catch (e) {
          if (!(e instanceof ApiError)) throw e;
          // What this try did is known, but not what became of one before it.
          if (!e.offline || e.neverSent) remember(e.kind === "conflict" ? undefined : sent);
          if (e.kind !== "conflict") throw e;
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
          use={async () => {
            // A newer one than the person chose is asked about first.
            const now = await client.call("thread-view", { params: { id: target.id } }).catch(() => newer);
            if (now.posts.at(-1)?.id !== newer.posts.at(-1)?.id) return meet(now);
            target.refresh();
            done();
          }}
        />
      )}
      {/* Newer asks the same with its own buttons. */}
      {before && !newer && (
        <p className="note">
          {words.kept}{" "}
          <button
            type="button"
            className="link"
            disabled={busy}
            onClick={() => {
              kept.clear();
              held.current = false;
              start(undefined);
              remember(undefined);
              another(newId());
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
            value={valueOf(values, field)}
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
