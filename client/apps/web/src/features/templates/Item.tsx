// Version changes are explicit. The current and proposed samples always have separate frames.
import { useEffect, useState } from "react";
import type { CatalogItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Link, artifactPath, navigate } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { Sample } from "./Sample.tsx";
import { ChangeRequest } from "./ChangeRequest.tsx";
import { Fold } from "./Fold.tsx";
import type { Definition } from "./fields.ts";
import { entryName, plainName, typeName } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { ApiError, errorLine, PlainError } from "@cadenza/app-transport";
import { backTo, builtIn, itemPath } from "./catalog.ts";
const words = S.templates;
export function Item({ kind, name }: { kind: string; name: string }) {
  const { client, toaster } = useServices();
  const [item, set] = useState<CatalogItem>();
  const [revision, reload] = useState(0);
  const [error, fail] = useState<unknown>();
  const [busy, lock] = useState(false);
  const [html, preview] = useState<string>();
  useEffect(() => {
    let live = true;
    fail(undefined);
    async function load() {
      const result = await client.call("catalog-item", { params: { kind, name } });
      if (!live) return;
      set(result);
      preview(undefined);
      const next = result.versions?.find((v) => v.version === result.entry.waiting_version);
      if (next) {
        const checked = await client.call("catalog-check", { body: { text: JSON.stringify(next.definition) } });
        if (live) preview(checked.entry?.html);
      }
    }
    void load().catch((e) => {
      if (live) fail(e);
    });
    return () => {
      live = false;
    };
  }, [client, kind, name, revision]);
  const params = { kind, name };
  const pending = item?.entry.waiting_version;
  const next = item?.versions?.find((v) => v.version === pending)?.definition as Definition | undefined;
  // Deleted, then added again: nothing is back until somebody chooses.
  const gone = item?.entry.missing === name;
  const others = item?.versions?.filter((v) => v.version !== pending && (gone || v.version !== item.entry.version)) ?? [];
  async function act(action: "use" | "discard" | "delete" | "update", version = pending) {
    lock(true);
    fail(undefined);
    try {
      if (action === "delete") {
        await client.call("catalog-delete", { params });
        toaster.show(words.deleted, () => {
          void client.call("catalog-restore", { params }).then(
            () => navigate(`/templates/item/${kind}/${name}`),
            (e) => toaster.show(errorLine(e)),
          );
        });
        navigate("/templates");
        return;
      }
      if (action === "update") await client.call("catalog-save", { body: { text: JSON.stringify(item?.definition) } });
      else if (action === "use" && version) await client.call("catalog-use", { params, body: { version } });
      else await client.call("catalog-discard", { params });
      if (action === "discard" && gone) {
        navigate("/templates");
        return;
      }
      set(undefined);
      reload((n) => n + 1);
    } catch (e) {
      const unfit = action === "update" && e instanceof ApiError && e.kind === "invalid";
      fail(unfit ? new PlainError(words.noFit((item?.blocks ?? []).map((b) => `${plainName(b.name)} version ${b.in_use}`))) : e);
    } finally {
      lock(false);
    }
  }
  const title = entryName({ kind, name, title: item?.entry.title });
  const def = item?.definition as Definition | undefined;
  return (
    <>
      <div className="head">
        <Link className="back" aria-label={words.back} to={backTo("/templates")} back>
          ←
        </Link>
        <h1>{title}</h1>
        {item && !item.entry.missing && (
          <Link className="btn pri" to={itemPath(item.entry, true)}>
            {words.use}
          </Link>
        )}
      </div>
      {error ? <ErrorText error={error} onRetry={item ? undefined : () => reload((n) => n + 1)} /> : null}
      {item && def && (
        <>
          <p>{item.entry.use_for}</p>
          {gone && pending ? (
            <p role="alert">{words.comesBack(kind, pending)}</p>
          ) : (
            item.entry.missing && <p role="alert">{item.entry.missing} is missing.</p>
          )}
          {!!item.blocks?.length && (
            <div className="note">
              {item.blocks.map((b) => (
                <p key={b.name}>{words.keepsBlock(item.titles?.[b.name] || plainName(b.name), b.version, b.in_use)}</p>
              ))}
              <button className="btn" disabled={busy} onClick={() => void act("update")}>
                {words.update(item.blocks.some((b) => b.in_use < b.version))}
              </button>
            </div>
          )}
          <div className="two detail">
            <div className="box">
              <h2>
                {words.sample} · Version {item.entry.version}
              </h2>
              <Sample
                html={item.entry.html}
                title={title}
                name={builtIn(item.entry) && kind === "block" ? name : undefined}
                definition={def}
                kept={item.blocks}
              />
              {pending && <p className="note">{words.keep(kind, item.entry.version)}</p>}
            </div>
            {pending && next && (
              <div className="box">
                <h2>Version {pending} is ready</h2>
                {(next.title ?? "") !== (item.entry.title ?? "") && <p>{words.newTitle(entryName({ kind, name, title: next.title }))}</p>}
                <Sample html={html} title={`Version ${pending}`} definition={next} />
                <div className="foot">
                  <button className="btn pri" disabled={busy} onClick={() => void act("use")}>
                    {words.useVersion(pending)}
                  </button>
                  <button className="btn" disabled={busy} onClick={() => void act("discard")}>
                    {words.discard}
                  </button>
                </div>
              </div>
            )}
            <div className="box">
              <h2>{words.fields}</h2>
              {[
                ...(def.fields ?? []).map((f) => ({ ...f, of: f.type })),
                // A built-in block on its own is one slot, "value".
                ...(def.slots ?? []).map((s) => ({ ...s, of: s.block, name: s.name === "value" ? title : s.name })),
              ].map((f) => (
                <p className="row" key={f.name}>
                  {f.label || plainName(f.name)}{" "}
                  <small className="note">
                    {typeName(f.of, item.titles)}
                    {f.required && ` · ${words.needed.toLowerCase()}`}
                  </small>
                </p>
              ))}
              <h2>{words.used}</h2>
              {item.used_in?.length ? (
                item.used_in.map((thread) => (
                  <Link className="link" key={thread.id} to={artifactPath(thread.id)}>
                    {thread.title}
                  </Link>
                ))
              ) : (
                <p className="note">{words.unused}</p>
              )}
              {item.used_in_more && <p className="note">{words.newest}</p>}
              {others.length > 0 && (
                <Fold title={words.earlier}>
                  {others.map((v) => (
                    <p key={v.version}>
                      <button className="link" disabled={busy} onClick={() => void act("use", v.version)}>
                        {words.useVersion(v.version)}
                      </button>
                    </p>
                  ))}
                </Fold>
              )}
              <Fold title={words.agents}>
                <p>{def.guide}</p>
                <pre>{JSON.stringify(def, null, 2)}</pre>
              </Fold>
              {!builtIn(item.entry) && (
                <>
                  <ChangeRequest kind={kind} name={name} />
                  {!gone && (
                    <button className="link danger" disabled={busy} onClick={() => void act("delete")}>
                      {words.removeItem}
                    </button>
                  )}
                </>
              )}
            </div>
          </div>
        </>
      )}
    </>
  );
}
