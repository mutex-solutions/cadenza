import { Icon, MenuButton, useOpeningClick, type MenuParts } from "@cadenza/ui-web";
import { useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { AccessSign } from "../../../app/AccessSign.tsx";
import { useKeys } from "../../../app/keys.tsx";
import { inReadingPane } from "../keys.ts";
import "./iconButton.css";
import "./ui.css";

/** What the menu keeps free above the window's lower edge, in px. */
const EDGE = 12;

export interface MenuItem {
  label: string;
  /** A second line, e.g. the current setting. */
  sub?: string;
  /** Words of who can read it, whose sign stands before the second line. */
  readers?: string;
  /** The letter that picks it while the menu is open. */
  hint?: string;
  danger?: boolean;
  disabled?: boolean;
  onSelect: () => void;
}

/** A button that drops a menu down under itself, never leaving the screen. */
export function Menu({ label, items }: { label: string; items: MenuItem[] }) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const parts: MenuParts = { label, id: useId(), button, open, setOpen };
  return (
    <span className="cz-menu-wrap">
      <MenuButton {...parts} className="cz-icon-btn">
        <Icon name="more" size={20} />
      </MenuButton>
      <MenuList {...parts} items={items} />
    </span>
  );
}

/** What a menu's button opens; nothing while it is closed. Beside the button, in a .cz-menu-wrap. */
function MenuList({ label, id, button, open, setOpen, items }: MenuParts & { items: MenuItem[] }) {
  const list = useRef<HTMLDivElement>(null);
  useOpeningClick(open);
  // It takes all the height under its button, and scrolls only when that isn't enough.
  // Set on the element itself: kept in state, every opening would draw twice.
  useLayoutEffect(() => {
    if (!open) return;
    const fit = () => {
      const menu = list.current;
      if (menu) menu.style.maxHeight = `${window.innerHeight - menu.getBoundingClientRect().top - EDGE}px`;
    };
    fit();
    window.addEventListener("resize", fit);
    return () => window.removeEventListener("resize", fit);
  }, [open]);
  useKeys({
    menu: (e) => {
      if (!inReadingPane(e.target) || !button.current?.isConnected) return false;
      setOpen(true);
    },
  });

  // Layout effect: the keys, Esc too, reach the menu from the moment it is on the page.
  useLayoutEffect(() => {
    if (open) list.current?.querySelector<HTMLElement>("[role=menuitem]")?.focus();
  }, [open]);

  useEffect(() => {
    if (!open) return;
    const away = (e: MouseEvent) => {
      if (!list.current?.contains(e.target as Node) && !button.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("mousedown", away);
    return () => document.removeEventListener("mousedown", away);
  }, [button, open, setOpen]);

  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  const pick = (item: MenuItem) => {
    if (item.disabled) return;
    // Focus goes back first: a dialog the item opens returns it there.
    close();
    item.onSelect();
  };

  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    const all = [...(list.current?.querySelectorAll<HTMLElement>("[role=menuitem]") ?? [])];
    const at = all.indexOf(document.activeElement as HTMLElement);
    if (e.key === "Escape") return close();
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      all[(at + step + all.length) % all.length]?.focus();
      return;
    }
    const byHint = items.find((i) => i.hint === e.key);
    if (byHint && !e.ctrlKey && !e.metaKey && !e.altKey) {
      e.preventDefault();
      pick(byHint);
    }
  };

  if (!open) return null;
  return (
    <div className="cz-menu" role="menu" id={id} aria-label={label} ref={list} onKeyDown={onKey} tabIndex={-1}>
      {items.map((item) => (
        <button
          key={item.label}
          type="button"
          role="menuitem"
          aria-disabled={item.disabled}
          tabIndex={-1}
          className={item.danger ? "cz-menu-item danger" : "cz-menu-item"}
          aria-keyshortcuts={item.hint}
          onClick={() => pick(item)}
        >
          <span className="cz-menu-text">
            {item.label}
            {item.sub && (
              <small>
                {item.readers && <AccessSign words={item.readers} size={14} />}
                {item.sub}
              </small>
            )}
          </span>
          {item.hint && (
            <kbd className="cz-key" aria-hidden="true">
              {item.hint}
            </kbd>
          )}
        </button>
      ))}
    </div>
  );
}
