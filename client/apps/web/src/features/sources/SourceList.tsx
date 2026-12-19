import { Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useLibrary } from "../library/useLibrary.ts";
import { statusWord } from "./wording.ts";
import { useSources } from "./useSources.ts";

function Count({ n, label }: { n: number; label: string }) {
  return n > 0 ? (
    <b className="cnt" aria-label={label}>
      {n}
    </b>
  ) : null;
}

/**
 * The sources in the sidebar (MP-2): each server with its status and what
 * needs you there. Choosing one shows only it; All shows every source.
 * Shown only when this server lets its web app add others and there is one.
 */
export function SourceList() {
  const { sources } = useServices();
  const st = useSources();
  const home = useLibrary();
  if (!st.enabled || st.sources.length === 0) return null;
  const homeNeeds = home.counts?.needs_you ?? 0;
  const allNeeds = homeNeeds + st.sources.reduce((n, v) => n + v.needs, 0);
  const pick = (id: string | null) => sources.setOnly(st.only === id ? null : id);
  return (
    <nav className="src-list" aria-label="Sources">
      <button type="button" className="src-row" aria-pressed={st.only === null} onClick={() => sources.setOnly(null)}>
        <span className="src-name">All sources</span>
        <Count n={allNeeds} label={`${allNeeds} need you`} />
      </button>
      <button type="button" className="src-row" aria-pressed={st.only === "home"} onClick={() => pick("home")}>
        <i className={`src-dot${home.error?.offline ? " off" : ""}`} aria-hidden="true" />
        <span className="src-name">{st.homeName}</span>
        <Count n={homeNeeds} label={`${homeNeeds} need you`} />
      </button>
      {st.sources.map((v) => {
        const word = statusWord(v.status);
        return (
          <button
            key={v.source.id}
            type="button"
            className="src-row"
            aria-pressed={st.only === v.source.id}
            onClick={() => (v.status === "signed-out" ? void sources.signIn(v.source.id) : pick(v.source.id))}
          >
            <i className={`src-dot${v.status === "ok" ? "" : " off"}`} aria-hidden="true" />
            <span className="src-name">{v.source.name}</span>
            {word && <span className="src-st">{v.status === "signed-out" ? "Sign in again" : word}</span>}
            <Count n={v.needs} label={`${v.needs} need you`} />
          </button>
        );
      })}
      <button type="button" className="src-row src-add" onClick={() => sources.setAdding(true)}>
        <Icon name="plus" size={14} />
        <span className="src-name">Add a server</span>
      </button>
    </nav>
  );
}
