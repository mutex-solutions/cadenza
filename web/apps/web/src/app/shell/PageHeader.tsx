import { useSyncExternalStore, type ReactNode } from "react";
import { S } from "@cadenza/strings";
import { Icon } from "../../components/Icon.tsx";
import { useServices } from "../services.tsx";
import { sidebarPref } from "../prefs.ts";
import { Link } from "../router.tsx";

/** One part of the path in the header; with `to` it is a link, with `onClick` a button (e.g. filter to a session). */
export interface Crumb {
  label: string;
  to?: string;
  onClick?: () => void;
}

/**
 * The header of a screen beside the sidebar (plan 5.2): where you are, as a
 * path (`vm0 › shop-web › title`), and the screen's own buttons on the right.
 * With the sidebar hidden it starts with the sidebar icon, showing what needs
 * you, and "Library ›".
 */
export function PageHeader({ crumbs, actions }: { crumbs: Crumb[]; actions?: ReactNode }) {
  const shown = sidebarPref.use();
  const { library } = useServices();
  const need = useSyncExternalStore(library.subscribe, () => library.getState().counts?.needs_you ?? 0);
  const last = crumbs.length - 1;
  return (
    <header className="page-h">
      {!shown && (
        <button
          type="button"
          className="ibtn side-btn"
          aria-label={need ? `${S.sidebar.show}, ${need} need you` : S.sidebar.show}
          title={`${S.sidebar.show} · shift L`}
          onClick={() => sidebarPref.set(true)}
        >
          <Icon name="panel" size={18} />
          {need > 0 && <b className="cnt">{need}</b>}
        </button>
      )}
      <nav className="crumbs" aria-label={S.sidebar.where}>
        {!shown && (
          <>
            <Link to="/">{S.library.title}</Link>
            <i aria-hidden="true">›</i>
          </>
        )}
        {crumbs.map((c, i) => (
          <span key={i} className="crumb">
            {i === last ? (
              <span aria-current="page">{c.label}</span>
            ) : c.to ? (
              <Link to={c.to}>{c.label}</Link>
            ) : c.onClick ? (
              <button type="button" onClick={c.onClick}>
                {c.label}
              </button>
            ) : (
              <span>{c.label}</span>
            )}
            {i < last && <i aria-hidden="true">›</i>}
          </span>
        ))}
      </nav>
      <span className="spacer" />
      {actions}
    </header>
  );
}
