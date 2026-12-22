import { useEffect, useState, type ReactNode } from "react";
import { S } from "@cadenza/strings";
import { Icon } from "@cadenza/ui-web";
import { Link } from "../router.tsx";

/**
 * The bar on top of a page of its own (Settings, the editor) and of the
 * reading view on a phone; the title shows once the page has scrolled under it.
 */
export function BackBar({
  to = "/",
  label = S.library.title,
  title,
  actions,
}: {
  to?: string;
  label?: string;
  title?: string;
  actions?: ReactNode;
}) {
  const [solid, setSolid] = useState(false);
  useEffect(() => {
    const on = () => setSolid(window.scrollY > 8);
    on();
    window.addEventListener("scroll", on, { passive: true });
    return () => window.removeEventListener("scroll", on);
  }, []);
  return (
    <header className={`back-bar${solid ? " solid" : ""}`}>
      <Link to={to} back className="back">
        <Icon name="back" size={24} />
        <span>{label}</span>
      </Link>
      {title && (
        <span className="back-mid" aria-hidden={!solid}>
          {title}
        </span>
      )}
      <span className="spacer" />
      {actions}
    </header>
  );
}
