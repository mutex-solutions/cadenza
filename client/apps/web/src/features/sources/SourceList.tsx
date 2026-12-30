import { Icon } from "@cadenza/ui-web";
import { useServices, useSync } from "../../app/services.tsx";
import { useLibrary } from "../library/useLibrary.ts";
import { isAway } from "./sourceModel.ts";
import { statusWord } from "./wording.ts";
import { sourceNames } from "./sourceNames.ts";
import { useSources } from "./useSources.ts";
import "./registry.ts";

function Count({ n, label }: { n: number; label: string }) {
  return n > 0 ? (
    <b className="cnt" aria-label={label}>
      {n}
    </b>
  ) : null;
}

/**
 * The sources in the sidebar, each with its status and what needs you there. Shown only when this server lets its
 * web app add others and there is one.
 */
export function SourceList() {
  const { sources, homeLibrary } = useServices();
  const st = useSources();
  const home = useLibrary();
  const away = useSync(isAway);
  if (!st.enabled || st.sources.length === 0) return null;
  const { hint } = sourceNames(st);
  const homeHost = hint("");
  const homeNeeds = home.counts?.needs_you ?? 0;
  const allNeeds = homeNeeds + st.sources.reduce((n, v) => n + v.needs, 0);
  const show = (id: string | null) => {
    if (id === st.only) return;
    homeLibrary.sort();
    sources.setOnly(id);
  };
  const pick = (id: string) => show(st.only === id ? null : id);
  return (
    <nav className="src-list" aria-label="Sources">
      <button type="button" className="src-row" aria-pressed={st.only === null} onClick={() => show(null)}>
        <span className="src-name">All sources</span>
        <Count n={allNeeds} label={`${allNeeds} need you`} />
      </button>
      <button type="button" className="src-row" aria-pressed={st.only === "home"} onClick={() => pick("home")}>
        <i className={`src-dot${away || home.error?.offline ? " off" : ""}`} aria-hidden="true" />
        <span className="src-name">
          {st.homeName}
          {homeHost && <small>{homeHost}</small>}
        </span>
        <Count n={homeNeeds} label={`${homeNeeds} need you`} />
      </button>
      {st.sources.map((v) => {
        const word = statusWord(v.status);
        const host = hint(v.source.id);
        return (
          <button
            key={v.source.id}
            type="button"
            className="src-row"
            aria-pressed={st.only === v.source.id}
            onClick={() => (v.status === "signed-out" ? void sources.full.signIn(v.source.id) : pick(v.source.id))}
          >
            <i className={`src-dot${v.status === "ok" ? "" : " off"}`} aria-hidden="true" />
            <span className="src-name">
              {v.source.name}
              {host && <small>{host}</small>}
            </span>
            {word && <span className="src-st">{v.status === "signed-out" ? "Sign in again" : word}</span>}
            <Count n={v.needs} label={`${v.needs} need you`} />
          </button>
        );
      })}
      <button type="button" className="src-row src-add" onClick={() => sources.setAdding(true)}>
        <Icon name="plus" size={14} />
        <span className="src-name">Add server</span>
      </button>
    </nav>
  );
}
