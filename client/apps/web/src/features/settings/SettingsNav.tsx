/** Settings' rail: each group's sections, the open one marked, then other sources as links that open a new tab. */
import { useRef } from "react";
import { Icon } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useRowKeys } from "../../app/rowKeys.ts";
import type { OtherSource, SettingsGroup } from "./sections.ts";

export function SettingsNav({
  groups,
  current,
  others,
}: {
  groups: readonly SettingsGroup[];
  current: string | null;
  others: readonly OtherSource[];
}) {
  const rail = useRef<HTMLElement>(null);
  useRowKeys(rail, "a.set-cell", { main: true });
  return (
    <nav ref={rail} className="set-rail" aria-label="Settings sections" data-keylist>
      {groups.map((g) => (
        <div key={g.title} className="set-rail-group">
          <h2 className="set-lbl">{g.title}</h2>
          <ul className="set-cells">
            {g.sections.map((s) => (
              <li key={s.key}>
                <Link
                  to={`/settings/${s.key}`}
                  className={`set-cell${current === s.key ? " on" : ""}`}
                  aria-current={current === s.key ? "page" : undefined}
                >
                  <span className="set-tx">
                    <span className="set-ink">{s.label}</span>
                    <small>{s.hint}</small>
                  </span>
                  <span className="set-chev" aria-hidden="true">
                    <Icon name="chev" size={18} />
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </div>
      ))}
      {others.length > 0 && (
        <div className="set-rail-group">
          <h2 className="set-lbl">Other sources</h2>
          <ul className="set-cells">
            {others.map((o) => (
              <li key={o.id}>
                <a href={o.url} target="_blank" rel="noopener noreferrer" className="set-cell">
                  <span className="set-tx">
                    <span className="set-ink">{o.name}</span>
                    <small className={others.some((other) => other.id !== o.id && other.name === o.name) ? "mono set-distinct" : "mono"}>
                      {new URL(o.url).host}
                    </small>
                  </span>
                  <span className="set-chev set-out" aria-hidden="true">
                    ↗
                  </span>
                </a>
              </li>
            ))}
          </ul>
        </div>
      )}
    </nav>
  );
}
