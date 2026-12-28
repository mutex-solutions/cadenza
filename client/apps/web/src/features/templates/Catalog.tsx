// Recent is deliberately separate from the searchable groups. Filtering never waits on the server.
import { useEffect, useState } from "react";
import type { CatalogEntry, CatalogList } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Link } from "../../app/router.tsx";
import { putSearch, searchHere } from "../../app/searchAddress.ts";
import { useServices } from "../../app/services.tsx";
import { entryName, groupName, namesakes, textHas } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { builtIn, itemPath } from "./catalog.ts";
import { CardSample } from "./Sample.tsx";
const words = S.templates;
const groups = ["yours", "reports", "decisions", "changes", "pages", "blocks"];
function section(e: CatalogEntry) {
  if (!builtIn(e)) return "yours";
  if (e.kind === "block") return "blocks";
  return groups.includes(e.group) ? e.group : "pages";
}
export function Catalog({
  browse,
  pick,
  onPick,
  customOnly,
}: {
  browse: boolean;
  pick: boolean;
  customOnly?: boolean;
  onPick?: (entry: CatalogEntry) => void;
}) {
  const { client } = useServices();
  const [list, setList] = useState<CatalogList>();
  const [error, fail] = useState<unknown>();
  const [tries, again] = useState(0);
  // The page's search and filter stay in its address, so Back finds them again. A dialog has none of its own.
  const kept = browse && !onPick;
  const [query, search] = useState(() => (kept && searchHere()) || "");
  const [filter, show] = useState(() => (kept && (history.state as { filter?: number } | null)?.filter) || 0);
  useEffect(() => {
    if (kept) putSearch(query, { filter });
  }, [kept, query, filter]);
  useEffect(() => {
    let live = true;
    fail(undefined);
    client.call("catalog").then(
      (v) => {
        if (live) setList(v);
      },
      (e) => {
        if (live) fail(e);
      },
    );
    return () => {
      live = false;
    };
  }, [client, tries]);
  const home = pick ? "/templates/pick" : "/templates";
  const same = namesakes(list?.items ?? []);
  const alike = new Set([...same].map((e) => `${e.kind}/${e.name}`));
  const cards = (items: CatalogEntry[]) => (
    <div className="grid">
      {items.map((e) => {
        const content = (
          <>
            <CardSample entry={e} title={entryName(e)} />
            <div className="t">
              <div className="n">{entryName(e)}</div>
              <div className="m">
                {e.kind === "block" ? "Block" : "Template"} · {builtIn(e) ? "Built in" : "Yours"}
                {!builtIn(e) && alike.has(`${e.kind}/${e.name}`) && ` · ${e.name}`}
              </div>
              {e.waiting_version && <span className="tag wait">Version {e.waiting_version} is ready</span>}
              {e.missing && <div>{e.missing === e.name ? words.addedAgain : `${e.missing} is missing`}</div>}
            </div>
          </>
        );
        const key = itemPath(e, pick);
        return onPick ? (
          <button key={key} className="card" disabled={!!e.missing} onClick={() => onPick(e)}>
            {content}
          </button>
        ) : (
          <Link className="card" key={key} to={e.missing ? itemPath(e) : key}>
            {content}
          </Link>
        );
      })}
    </div>
  );
  const rows = (list?.items ?? []).filter(
    (e) =>
      (!customOnly || !builtIn(e)) &&
      (!onPick || e.kind === "block") &&
      [true, !builtIn(e), builtIn(e), e.kind === "template", e.kind === "block"][filter] &&
      textHas(`${entryName(e)} ${e.name} ${e.use_for} ${e.group}`, query),
  );
  const own = rows.filter((e) => !builtIn(e)).length;
  const paste = (
    <Link className="btn sec" to="/templates/paste">
      {words.paste}
    </Link>
  );
  return (
    <>
      {!onPick && (
        <div className="head">
          <Link className="back" aria-label={words.back} to={browse ? home : "/"}>
            ←
          </Link>
          <h1>{browse ? words.browse : pick ? words.from : words.title}</h1>
          {!pick && paste}
          {!browse && (
            <Link className="btn pri" to={home + "/browse"}>
              {words.all}
            </Link>
          )}
        </div>
      )}
      {error ? (
        <ErrorText error={error} onRetry={() => again((n) => n + 1)} />
      ) : !list ? (
        <p>{S.app.loading}</p>
      ) : customOnly && list.items.every(builtIn) ? (
        <p className="note">{words.noBlocks}</p>
      ) : browse ? (
        <>
          <input
            type="search"
            className="search"
            placeholder={onPick ? words.searchBlocks : words.search}
            aria-label={onPick ? words.searchBlocks : words.search}
            value={query}
            onChange={(e) => search(e.target.value)}
          />
          <div className="filters" role="group" aria-label="Show">
            {words.filters.slice(0, customOnly ? 0 : onPick ? 3 : 5).map((name, i) => (
              <button type="button" key={name} className="filter-item" aria-pressed={filter === i} onClick={() => show(i)}>
                {name}
              </button>
            ))}
          </div>
          {!rows.length && <p>{words.none}</p>}
          {groups.map((name) => {
            const items = rows.filter((e) => section(e) === name);
            return items.length ? (
              <section key={name}>
                <h2>
                  {groupName(name)}
                  <span>{items.length}</span>
                </h2>
                {cards(items)}
              </section>
            ) : null;
          })}
        </>
      ) : (
        <>
          <p className="note">{words.hint}</p>
          <h2>{words.recent}</h2>
          {list.recent?.length ? cards(list.recent.slice(0, 6)) : <p>{words.empty}</p>}
          <p>
            <Link className="link" to={home + "/browse"}>
              Browse all {rows.length - own} built in{own > 0 && ` and ${own} of yours`} →
            </Link>
          </p>
          {!pick && (
            <Link className="link" to="/templates/paste">
              {words.paste}
            </Link>
          )}
        </>
      )}
    </>
  );
}
