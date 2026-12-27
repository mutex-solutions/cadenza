// Only the checked text can be saved. A late response cannot approve a different paste.
import { useEffect, useState } from "react";
import type { CatalogCheck } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Link, navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { Sample } from "./Sample.tsx";
import { entryName, plainName } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { errorLine } from "@cadenza/app-transport";
import { itemPath, problemsOf, wireName } from "./catalog.ts";
import type { Definition } from "./fields.ts";
import { isRow } from "./sketch.ts";
const words = S.templates;
/** Whether the text is a whole definition, right or wrong, and not a sentence or a part of one. */
function isObject(text: string): boolean {
  try {
    return isRow(JSON.parse(text));
  } catch {
    return false;
  }
}
export function Paste() {
  const { client } = useServices();
  const [text, edit] = useState("");
  const [check, show] = useState<CatalogCheck>();
  const [name, rename] = useState("");
  const [error, fail] = useState("");
  const [tries, again] = useState(0);
  const [unchecked, missed] = useState<unknown>();
  const [busy, lock] = useState(false);
  const bytes = new TextEncoder().encode(text).length;
  useEffect(() => {
    if (!text.trim() || bytes > 262144) return;
    let live = true;
    missed(undefined);
    const timer = setTimeout(() => {
      void client.call("catalog-check", { body: { text } }).then(
        (v) => {
          if (live) {
            show(v);
            rename(plainName(v.entry?.name ?? ""));
          }
        },
        (e) => {
          if (live) missed(e);
        },
      );
    }, 250);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [client, text, bytes, tries]);
  const ok = check && !check.problems?.length && check.entry?.kind;
  const block = check?.entry?.kind === "block";
  const def = check?.definition as Definition | undefined;
  const count = (def?.fields ?? def?.slots)?.length ?? 0;
  // The name it came with stays as it is, unless somebody changes its words.
  const given = check?.entry?.name ?? "";
  const chosen = name === plainName(given) ? given : wireName(name);
  async function save() {
    if (!ok || busy || !chosen) return;
    lock(true);
    fail("");
    try {
      const body = { text, name: chosen };
      if (body.name !== check.entry.name) {
        const next = await client.call("catalog-check", { body });
        if (next.problems?.length || next.warnings?.some((warning) => !check.warnings?.includes(warning))) {
          show(next);
          lock(false);
          return;
        }
      }
      const result = await client.call("catalog-save", { body });
      navigate(itemPath({ ...check.entry, name: result.name }));
    } catch (e) {
      fail(errorLine(e));
      lock(false);
    }
  }
  return (
    <>
      <div className="head">
        <Link className="back" aria-label={words.back} to="/templates" back>
          ←
        </Link>
        <h1>{words.paste}</h1>
      </div>
      <div className="two">
        <form
          className="box"
          onSubmit={(e) => {
            e.preventDefault();
            void save();
          }}
        >
          <p className="note">{words.pasteHint}</p>
          <label htmlFor="source">Template</label>
          <textarea
            id="source"
            disabled={busy}
            spellCheck={false}
            value={text}
            onChange={(e) => {
              edit(e.target.value);
              show(undefined);
              fail("");
              missed(undefined);
            }}
          />
          {bytes > 262144 && <p role="alert">{words.limit}</p>}
          {error && <p role="alert">{error}</p>}
          <ErrorText error={unchecked} onRetry={() => again((n) => n + 1)} />
          {!!check?.problems?.length && (
            <div role="alert">
              {isObject(text) ? (
                check.problems.flatMap(problemsOf).map(({ what, fix }) => (
                  <p key={what}>
                    {errorLine(what)}
                    {fix && <small className="note"> {errorLine(fix)}</small>}
                  </p>
                ))
              ) : (
                <p>{words.notTemplate}</p>
              )}
            </div>
          )}
          {ok && (
            <>
              <p className="ok">
                ✓ This is a {check.entry.kind} with {count} {count === 1 ? "field" : "fields"}. Nothing in it reaches the internet.
              </p>
              <ul className="checks">
                <li>Size: {Math.ceil(bytes / 1024)} KB of 256 KB</li>
                <li>{words.checked}</li>
                {block && !check.warnings?.length && <li>{words.noOutside}</li>}
              </ul>
              {check.warnings?.map((w) => (
                <p className="note" key={w}>
                  {w}
                </p>
              ))}
              <label htmlFor="name">Name</label>
              <input className="in" id="name" value={name} required disabled={busy} onChange={(e) => rename(e.target.value)} />
            </>
          )}
          <div className="foot">
            <Link className="btn" to="/templates">
              {words.cancel}
            </Link>
            {ok && (
              <button disabled={busy || !chosen} className="btn pri">
                {block ? words.saveBlock : words.saveTemplate}
              </button>
            )}
          </div>
        </form>
        <div className="box">
          <h2>{words.preview}</h2>
          {ok && def && <Sample title={entryName(check.entry)} html={check.entry.html} definition={def} />}
          <p className="closed">{ok ? words.closed : words.nothing}</p>
        </div>
      </div>
    </>
  );
}
