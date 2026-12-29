// A fresh page, never a copy of sample data. Only the latest input may replace its preview.
import { useCallback, useEffect, useRef, useState, useMemo } from "react";
import type { CatalogItem, PagePreview } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";
import { useAskLeaving } from "../../app/useAskLeaving.tsx";
import { Link, artifactPath, navigate } from "../../app/router.tsx";
import { entryName, onlyYouAudience, pageProblem, plainName } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { ApiError, errorLine } from "@cadenza/app-transport";
import { useRetryWhenBack } from "../artifact/useRetryWhenBack.ts";
import { backTo, builtIn } from "./catalog.ts";
import { type Field, type Values, fieldsFor, complete, dataFor, shownWhileTyping, valueOf, wrong } from "./fields.ts";
import { FieldInput } from "./FieldInput.tsx";
import { HOME } from "../../app/unsentWords.ts";
import { claimForm, type KeptForm } from "./keptForm.ts";
import { newId, type Kept } from "./keptPlace.ts";
import { Preview } from "./Preview.tsx";
const words = S.templates;
export default function PageForm({ kind, name }: { kind: string; name: string }) {
  const { client, source, toaster } = useServices();
  const [kept, hold] = useState<KeptForm>();
  const place = source?.id ?? HOME;
  const [before, start] = useState<Kept>();
  const [item, setItem] = useState<CatalogItem>();
  const [fields, setFields] = useState<Field[]>([]);
  const [values, setValues] = useState<Values>({});
  const [title, setTitle] = useState("");
  const [pending, setPending] = useState(0);
  const [saving, save] = useState(false);
  const [error, fail] = useState("");
  const [tries, again] = useState(0);
  const [unread, missed] = useState<unknown>();
  const [tab, select] = useState("form");
  const [preview, show] = useState<PagePreview>();
  const [problem, warn] = useState("");
  const [lost, lose] = useState(false);
  const [draws, redraw] = useState(0);
  useRetryWhenBack(
    lost,
    useCallback(() => {
      if (lost) redraw((n) => n + 1);
    }, [lost]),
  );
  useEffect(() => {
    let live = true;
    let mine: KeptForm | undefined;
    missed(undefined);
    void client
      .call("catalog-item", { params: { kind, name } })
      .then(async (result) => {
        if (result.entry.missing) throw Error(plainName(result.entry.missing) + " is missing.");
        const inputs = await fieldsFor(client, result);
        if (!live) return;
        const form = (mine = await claimForm(place, `page/${kind}/${name}`));
        if (!live) return form.leave();
        const read = () => {
          const old = form.read(inputs);
          start(old);
          if (old) {
            setValues(old.values);
            setTitle(old.title ?? "");
          }
        };
        hold(form);
        setItem(result);
        setFields(inputs);
        const files = form.back();
        read();
        if (!files) return;
        setPending((n) => n + 1);
        await files;
        if (!live) return;
        read();
        setPending((n) => n - 1);
      })
      .catch((e) => {
        if (live) missed(e);
      });
    return () => {
      live = false;
      mine?.leave();
    };
  }, [client, kind, name, tries, place]);
  const [form, untouched] = useMemo(() => {
    // Words kept by an earlier version of the app have no id yet.
    const retry = before && values === before.values && title === (before.title ?? "") ? before.retry : undefined;
    return [{ values, title, retry: retry ?? newId() }, !!retry];
  }, [values, title, before]);
  useEffect(() => {
    if (item && !untouched) kept?.keep(form);
  }, [item, kept, form, untouched]);
  const { question } = useAskLeaving({
    loses: () => kept?.loses() ?? false,
    again: () => undefined,
    why: S.leaving.form,
    text: () => kept?.text(fields) ?? "",
  });
  const ownTitle = fields.some((f) => f.name === "title" && ["text", "long"].includes(f.type));
  const heading = (ownTitle ? String(values.title ?? "") : title).trim();
  const typed =
    Object.values(
      dataFor(
        fields.map((f) => ({ ...f, type: wrong(f, values) ? "" : f.type === "json" ? "" : f.type })),
        values,
      ),
    ).length > 0;
  // A built-in block on its own is one field, "value".
  const nameOf = (f: Field) => f.label || (kind === "block" && f.name === "value" ? entryName({ kind, name }) : plainName(f.name));
  const named = (which: (f: Field) => boolean) => fields.filter(which).map(nameOf);
  const unfit = named((f) => wrong(f, values));
  const missing = named((f) => !wrong(f, values) && !complete([f], values));
  const [data, drawn] = useMemo(() => {
    const dataOf = (answers: Values) => {
      if (!item || !complete(fields, answers)) return;
      const data = dataFor(fields, answers);
      return kind === "block" && builtIn(item.entry) ? data.value : data;
    };
    const data = dataOf(values);
    return [data, data === undefined ? dataOf(shownWhileTyping(fields, values)) : data];
  }, [fields, item, kind, values]);
  useEffect(() => {
    show(undefined);
    warn("");
    lose(false);
    if (drawn === undefined || !Object.keys(values).length) return;
    let live = true;
    const timer = setTimeout(() => {
      void client.call("page-preview", { body: { template: name, data: drawn } }).then(
        (v) => {
          if (live) show(v);
        },
        (e) => {
          if (!live) return;
          warn(pageProblem(e));
          lose(e instanceof ApiError && e.offline);
        },
      );
    }, 300);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [client, name, drawn, values, draws]);
  const ready = !!heading && data !== undefined && !pending && !saving;
  const onScreen = useOnScreen();
  async function create() {
    if (!ready) return;
    save(true);
    fail("");
    try {
      const result = await client.call("page-new", {
        body: { template: name, data, title: heading, retry_id: form.retry, ...onlyYouAudience },
      });
      kept?.end();
      const open = () => navigate(artifactPath(result.artifact_id));
      // Whoever went on to something else in the meantime stays there.
      if (onScreen.current) open();
      else toaster.news(words.saved(heading), open);
    } catch (e) {
      fail(problem || errorLine(e));
      save(false);
    }
  }
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        void create();
      }}
    >
      {question}
      <div className="head">
        <Link className="back" aria-label={words.back} to={backTo("/templates/pick")} back>
          ←
        </Link>
        <h1>New from {entryName({ kind, name, title: item?.entry.title })}</h1>
        <button
          type="button"
          className="btn sec"
          onClick={() => {
            kept?.end();
            navigate("/templates");
          }}
        >
          {words.cancel}
        </button>
        <button type="submit" className="btn pri" disabled={!ready}>
          {words.create}
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
      <ErrorText error={unread} onRetry={() => again((n) => n + 1)} />
      <div className="tabs" role="tablist">
        {[words.form, words.page].map((t) => (
          <button key={t} type="button" role="tab" aria-selected={tab === t.toLowerCase()} onClick={() => select(t.toLowerCase())}>
            {t}
          </button>
        ))}
      </div>
      <div className="two" data-tab={tab}>
        <fieldset disabled={saving || !!pending} className="box pane-form" key={before ? "kept" : "new"}>
          <p className="note">
            {before ? words.kept : words.start} {words.onlyYou}{" "}
            {before && (
              <button
                type="button"
                className="link"
                onClick={() => {
                  start(undefined);
                  setValues({});
                  setTitle("");
                }}
              >
                {words.startEmpty}
              </button>
            )}
          </p>
          {item && !ownTitle && (
            <>
              <label htmlFor="new-title">
                Title <small>{words.needed.toLowerCase()}</small>
              </label>
              <input className="in" id="new-title" required value={title} onChange={(e) => setTitle(e.target.value)} />
            </>
          )}
          {fields.map((f) => (
            <FieldInput
              key={f.name}
              field={f}
              value={valueOf(values, f)}
              change={(v) => {
                setValues((prev) => ({ ...prev, [f.name]: v }));
                if (!onScreen.current) kept?.late(f.name, v);
              }}
              busy={(delta) => {
                setPending((n) => n + delta);
                kept?.busy(delta);
              }}
            />
          ))}
        </fieldset>
        <div className="box pane-page page" aria-label={words.pageLabel}>
          <h3 className={heading ? "" : "ghost"}>{heading || "Title"}</h3>
          {problem ? (
            <p role="alert">{problem}</p>
          ) : preview ? (
            <Preview preview={preview} />
          ) : typed ? (
            <p className="closed">
              {missing.length ? words.addToSee(missing) : unfit.length && drawn === undefined ? words.checkToSee(unfit) : S.app.loading}
            </p>
          ) : (
            <>
              {fields
                .filter((f) => f.name !== "title")
                .map((f) => (
                  <div className="slot" key={f.name}>
                    {nameOf(f)}: {words.nothing.toLowerCase()}
                  </div>
                ))}
              <p className="closed">{words.fills}</p>
            </>
          )}
        </div>
      </div>
    </form>
  );
}

/** Whether the component is still there, for what ends after the person may have left. */
function useOnScreen() {
  const there = useRef(false);
  useEffect(() => {
    there.current = true;
    return () => void (there.current = false);
  }, []);
  return there;
}
