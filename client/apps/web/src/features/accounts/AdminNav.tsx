import { useRef } from "react";
import type { AdminSection } from "@cadenza/app-state/web";
import { Icon } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useRowKeys } from "../../app/rowKeys.ts";

/** /admin's section menu: one cell per section, in the Settings look; the open one is marked. */
export function AdminNav({ sections, current }: { sections: readonly AdminSection[]; current: string | null }) {
  const nav = useRef<HTMLElement>(null);
  useRowKeys(nav, "a.set-cell", { main: true });
  return (
    <nav ref={nav} className="set-rail" aria-label="Admin sections" data-keylist>
      <ul className="set-cells">
        {sections.map((s) => (
          <li key={s.key}>
            <Link
              to={`/admin/${s.key}`}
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
    </nav>
  );
}
