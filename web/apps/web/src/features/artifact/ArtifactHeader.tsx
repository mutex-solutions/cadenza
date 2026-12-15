import type { Crumb } from "@cadenza/app-state";
import { Link } from "../../app/router.tsx";
import { Menu, type MenuItem } from "./ui/Menu.tsx";

/**
 * The header over an artifact: where it is (`Library › vm0 › Claude Code ›
 * title`, plan §5.2) and its ⋯ menu. "Library" opens the full-page library.
 */
export function ArtifactHeader({ crumbs, menu }: { crumbs: Crumb[]; menu: MenuItem[] }) {
  return (
    <header className="cz-art-nav">
      <nav aria-label="Where this is" className="cz-crumbs">
        <Link to="/">Library</Link>
        {crumbs.map((c) => (
          <span key={c.label} className={c.current ? "cz-crumb current" : "cz-crumb"} aria-current={c.current ? "page" : undefined}>
            <span aria-hidden="true">›</span> {c.label}
          </span>
        ))}
      </nav>
      <Menu label="More" items={menu} />
    </header>
  );
}
