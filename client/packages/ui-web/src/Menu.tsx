import {
  useCallback,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type KeyboardEvent,
  type ReactNode,
  type RefObject,
} from "react";
import { createPortal, flushSync } from "react-dom";
import { focusedRow, menuItems, moveFocus, sameRow } from "./focus.ts";
import { Icon } from "./Icon.tsx";
import { MenuButton, type MenuParts } from "./MenuButton.tsx";
import { openedByKey, useOpeningClick } from "./useOpeningClick.ts";

/** What a menu keeps free between itself, its button and the window's edge, in px. */
const EDGE = 12;

/** What a long menu keeps free below itself, in px; with less room than MIN_ROOM it opens above its button. */
const LONG_EDGE = 16;
const MIN_ROOM = 200;

const SHEET = "(max-width: 40rem)";

function onSheetChange(f: () => void): () => void {
  if (typeof matchMedia !== "function") return () => {};
  const mq = matchMedia(SHEET);
  mq.addEventListener("change", f);
  return () => mq.removeEventListener("change", f);
}

const isSheet = () => typeof matchMedia === "function" && matchMedia(SHEET).matches;

export interface MenuProps {
  /** The button's accessible name, e.g. "More". */
  label: string;
  /** What the button shows (an icon, a word). */
  button: ReactNode;
  /** The menu's content; `close` closes it and puts focus back on the button, or on the row a key opened it from. */
  children: (close: () => void) => ReactNode;
  buttonClass?: string;
  /** Opened from outside, e.g. by a key. */
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** A title on the button, e.g. "Filter · f". */
  title?: string;
  /** -1 keeps the button out of the Tab order (a row's menu opens with "." instead). */
  tabIndex?: number;
  /** Many choices: it goes down to the window's edge, and a chevron stands there while there is more below. */
  long?: boolean;
}

/**
 * A button that drops a menu down under itself (above it near the window's lower edge), or a sheet from the bottom on
 * a phone. A letter runs the item that shows it; Esc closes and returns focus to the button, or to the row of a list
 * where a key opened it, so that the next key is for that row.
 */
export function Menu({ label, button, children, buttonClass, open: openProp, onOpenChange, title, tabIndex, long }: MenuProps) {
  const [own, setOwn] = useState(false);
  const open = openProp ?? own;
  const id = useId();
  const btn = useRef<HTMLButtonElement>(null);
  const setOpen = useCallback(
    (v: boolean) => {
      setOwn(v);
      onOpenChange?.(v);
    },
    [onOpenChange],
  );
  const parts: MenuParts = { label, id, button: btn, open, setOpen };
  return (
    <span className="menu-wrap">
      <MenuButton {...parts} className={buttonClass} title={title} tabIndex={tabIndex}>
        {button}
      </MenuButton>
      <MenuPopup {...parts} long={long}>
        {children}
      </MenuPopup>
    </span>
  );
}

/**
 * Whether the menu goes on below what shows: true while `end`, which stands after its last row, is out of sight. It is
 * measured before anything is painted: as the menu opens, as its height changes (`room`), as rows arrive and as it scrolls.
 */
function useMoreBelow(on: boolean, menu: RefObject<HTMLElement | null>, room: number | undefined) {
  const end = useRef<HTMLElement>(null);
  const [more, setMore] = useState(false);
  useLayoutEffect(() => {
    const root = menu.current;
    const last = end.current;
    if (!on || !root || !last) return;
    const measure = () => setMore(last.getBoundingClientRect().top > root.getBoundingClientRect().bottom);
    const now = () => flushSync(measure);
    measure();
    const rows = new MutationObserver(now);
    rows.observe(root, { childList: true, characterData: true, subtree: true });
    root.addEventListener("scroll", now);
    window.addEventListener("resize", now);
    return () => {
      rows.disconnect();
      root.removeEventListener("scroll", now);
      window.removeEventListener("resize", now);
    };
  }, [on, menu, room]);
  return [end, more] as const;
}

/** What a menu's button opens; nothing while it is closed. Beside the button, in a .menu-wrap. */
export function MenuPopup({
  label,
  id,
  button: btn,
  open,
  setOpen,
  children,
  long = false,
}: MenuParts & Pick<MenuProps, "children" | "long">) {
  const pop = useRef<HTMLDivElement>(null);
  const scrim = useRef<HTMLSpanElement>(null);
  const [flip, setFlip] = useState(false);
  const [up, setUp] = useState(false);
  const [room, setRoom] = useState<number>();
  const sheet = useSyncExternalStore(onSheetChange, isSheet);
  const [end, more] = useMoreBelow(open && long, pop, room);

  useOpeningClick(open);
  const from = useRef<HTMLElement>(undefined);
  // Before the first item takes focus, below.
  useLayoutEffect(() => {
    from.current = open && openedByKey() ? focusedRow() : undefined;
  }, [open]);
  const close = useCallback(() => {
    const back = sameRow(from.current) ?? btn.current;
    setOpen(false);
    back?.focus();
  }, [btn, setOpen]);

  useLayoutEffect(() => {
    if (!open || !pop.current) return;
    const r = pop.current.getBoundingClientRect();
    setFlip(r.right > window.innerWidth);
    if (sheet || !btn.current) return;
    const b = btn.current.getBoundingClientRect();
    if (long) {
      // Its choices can still be on their way: it has the room, whatever it holds now.
      const { top } = r;
      const fit = () => {
        const below = window.innerHeight - top - LONG_EDGE;
        const above = b.top - LONG_EDGE;
        const opensUp = below < MIN_ROOM && above > below;
        setUp(opensUp);
        setRoom(Math.min(opensUp ? above : below, window.innerHeight - 2 * LONG_EDGE));
      };
      fit();
      window.addEventListener("resize", fit);
      return () => {
        window.removeEventListener("resize", fit);
        setUp(false);
        setRoom(undefined);
      };
    }
    const below = window.innerHeight - b.bottom - EDGE;
    const above = b.top - EDGE;
    const opensUp = r.height > below && above > below;
    setUp(opensUp);
    // Taller than either side: it scrolls inside the larger one.
    setRoom(r.height > Math.max(below, above) ? Math.max(below, above) : undefined);
    return () => {
      setUp(false);
      setRoom(undefined);
    };
  }, [btn, open, sheet, long]);

  // On opening, and when the content changes under focus (a sub-page), focus the first item.
  useLayoutEffect(() => {
    const el = pop.current;
    if (!open || !el || el.contains(document.activeElement)) return;
    (menuItems(el)[0] ?? el).focus();
  });

  useEffect(() => {
    if (!open) return;
    const away = (e: PointerEvent) => {
      const t = e.target as Node;
      // The scrim closes it with a click of its own, which can tell the second click of a double click.
      if (t !== scrim.current && !pop.current?.contains(t) && !btn.current?.contains(t)) setOpen(false);
    };
    document.addEventListener("pointerdown", away);
    return () => document.removeEventListener("pointerdown", away);
  }, [btn, open, setOpen]);

  // On focus alone Firefox leaves a row that is in sight where it is, also under the chevron.
  const reach = (row?: HTMLElement) => {
    row?.focus();
    if (long) row?.scrollIntoView?.({ block: "nearest" });
  };

  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (!pop.current) return;
    const items = menuItems(pop.current);
    if (e.key === "Escape") close();
    else if (e.key === "ArrowDown") reach(moveFocus(items, 1));
    else if (e.key === "ArrowUp") reach(moveFocus(items, -1));
    else if (e.key === "Home") reach(items[0]);
    else if (e.key === "End") reach(items[items.length - 1]);
    else if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !(e.target instanceof HTMLInputElement)) {
      // The exact letter first: s and S can be two items.
      const hit = items.find((el) => el.dataset.hotkey === e.key) ?? items.find((el) => el.dataset.hotkey === e.key.toLowerCase());
      if (!hit) return;
      hit.click();
    } else return;
    e.preventDefault();
    e.stopPropagation();
  };

  // Below 40rem the menu is a sheet from the bottom over a scrim; a tap on the scrim closes it. The sheet goes to
  // <body> because a header with backdrop-filter would pin a fixed child to itself instead of the window.
  const popup = (
    <>
      <span ref={scrim} className="menu-scrim" aria-hidden="true" onClick={() => setOpen(false)} />
      {/* The popup handles arrow keys for the items inside it (WAI-ARIA menu pattern). */}
      <div
        ref={pop}
        id={id}
        role="menu"
        aria-label={label}
        tabIndex={-1}
        className={`menu${flip ? " menu-end" : ""}${up ? " menu-up" : ""}${long ? " menu-long" : ""}${more ? " has-more" : ""}`}
        style={sheet ? undefined : { maxHeight: room }}
        onKeyDown={onKey}
      >
        {children(close)}
        {long && (
          <>
            <i ref={end} />
            <span className="mi-more" aria-hidden="true">
              <Icon name="down" size={16} />
            </span>
          </>
        )}
      </div>
    </>
  );

  return open && (sheet ? createPortal(popup, document.body) : popup);
}

export interface MenuItemProps {
  children: ReactNode;
  onSelect: () => void;
  /** A letter that runs it while the menu is open; shown at the end of the row. */
  hotkey?: string;
  /** For radio choices (Group by, Theme): shows a check and reads as checked. */
  checked?: boolean;
  /** With checked: one of several that can be on together (menuitemcheckbox), not a single choice. */
  multi?: boolean;
  /** Smaller words under the label. */
  hint?: string;
  danger?: boolean;
  icon?: ReactNode;
  /** One of the row above it: its icon stands further in, and `label` says what the words alone don't. */
  inner?: { label: string };
}

/** One row of a Menu. */
export function MenuItem({ children, onSelect, hotkey, checked, multi, hint, danger, icon, inner }: MenuItemProps) {
  const radio = checked !== undefined;
  return (
    <button
      type="button"
      role={radio ? (multi ? "menuitemcheckbox" : "menuitemradio") : "menuitem"}
      aria-checked={radio ? checked : undefined}
      aria-label={inner?.label}
      tabIndex={-1}
      className={`mi${danger ? " danger" : ""}${inner ? " in" : ""}`}
      data-hotkey={hotkey}
      onClick={onSelect}
    >
      {radio && (
        <span className="mi-ck" aria-hidden="true">
          {checked ? "✓" : ""}
        </span>
      )}
      {icon && <span className="mi-ic">{icon}</span>}
      <span className="mi-tx">
        {children}
        {hint && <small>{hint}</small>}
      </span>
      {hotkey && (
        <kbd className="kh" aria-hidden="true">
          {hotkey}
        </kbd>
      )}
    </button>
  );
}
