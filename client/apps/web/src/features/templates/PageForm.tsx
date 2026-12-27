// A fresh page, never a copy of sample data. Only the latest input may replace its preview.
import { useCallback, useEffect, useState, useMemo } from "react";
import type { CatalogItem, PagePreview } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useServices } from "../../app/services.tsx";
import { Link, artifactPath, navigate } from "../../app/router.tsx";
import { entryName, plainName } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { ApiError, errorLine } from "@cadenza/app-transport";
import { useRetryWhenBack } from "../artifact/useRetryWhenBack.ts";
import { backTo, builtIn } from "./catalog.ts";
import { type Field, type Values, fieldsFor, complete, dataFor, shownWhileTyping, wrong } from "./fields.ts";
import { FieldInput } from "./FieldInput.tsx";
import { HOME } from "../../app/unsentWords.ts";
import { keptForm, type Kept } from "./keptForm.ts";
import { Preview } from "./Preview.tsx";
const words = S.templates;
export default function PageForm({ kind, name }: { kind: string; name: string }) {
  const { client, source } = useServices();
  const [kept] = useState(() => keptForm(source?.id ?? HOME, `page/${kind}/${name}`));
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
    missed(undefined);
    void client
      .call("catalog-item", { params: { kind, name } })
      .then(async (result) => {
        if (result.entry.missing) throw Error(plainName(result.entry.missing) + " is missing.");
        const inputs = await fieldsFor(client, result);
        if (live) {
          setItem(result);
          setFields(inputs);
          const old = kept.read(inputs);
          start(old);
          if (old) {
            setValues(old.values);
            setTitle(old.title ?? "");
          }
        }
      })
      .catch((e) => {
        if (live) missed(e);
      });
    return () => {
      live = false;
    };
  }, [client, kind, name, tries, kept]);
  useEffect(() => {
    if (item && !(values === before?.values && title === (before.title ?? ""))) kept.keep({ values, title });
  }, [item, kept, values, title, before]);
  const ownTitle = fields.some((f) => f.name === "title" && ["text", "long"].includes(f.type));
  const heading = (ownTitle ? String(values.title ?? "") : title).trim();
  const typed =
    Object.values(
      dataFor(
        fields.map((f) => ({ ...f, type: wrong(f, values) ? "" : f.type === "json" ? "" : f.type })),
        values,
      ),
    ).length > 0;
  const named = (which: (f: Field) => boolean) => fields.filter(which).map((f) => f.label || plainName(f.name));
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
          warn(errorLine(e));
          lose(e instanceof ApiError && e.offline);
        },
      );
    }, 300);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [client, name, drawn, values, draws]);
  const body = useMemo(
    () => ({
      template: name,
      data,
      title: heading,
      retry_id: Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, "0")).join(""),
    }),
    [name, data, heading],
  );
  const ready = !!heading && data !== undefined && !pending && !saving;
  async function create() {
    if (!ready) return;
    save(true);
    fail("");
    try {
      const result = await client.call("page-new", { body });
      kept.clear();
      navigate(artifactPath(result.artifact_id));
    } catch (e) {
      fail(errorLine(e));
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
      <div className="head">
        <Link className="back" aria-label={words.back} to={backTo("/templates/pick")} back>
          ←
        </Link>
        <h1>New from {entryName({ kind, name })}</h1>
        <button
          type="button"
          className="btn sec"
          onClick={() => {
            kept.clear();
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
            {before ? words.kept : words.start}{" "}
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
              value={values[f.name]}
              change={(v) => setValues((prev) => ({ ...prev, [f.name]: v }))}
              busy={(delta) => setPending((n) => n + delta)}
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
                    {f.label || plainName(f.name)}: {words.nothing.toLowerCase()}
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
