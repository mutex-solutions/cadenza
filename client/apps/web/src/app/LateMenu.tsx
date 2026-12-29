import { useEffect, useId, useLayoutEffect, useRef, useState, useSyncExternalStore, type ComponentType, type ReactNode } from "react";
import { S } from "@cadenza/strings";
import { useFirstScreen, withFirstScreen } from "./firstScreen.ts";
import { lazy, LoadingBoundary } from "./lazy.ts";
import { byItself, getServer, onTrouble } from "./staleChunks.ts";
import { composing, MenuButton, type MenuParts } from "@cadenza/ui-web";

/** A menu in its own file. */
export interface MenuFile {
  Menu: ComponentType<MenuParts>;
  /** Asks for the file, for the menu to be there when it is pressed. */
  fetch: () => () => void;
  /** Somebody pressed the menu. */
  ask: () => void;
}

export function menuFile(load: () => Promise<{ default: ComponentType<MenuParts> }>): MenuFile {
  const part = byItself();
  const Menu = lazy(load, part);
  return { Menu, fetch: Menu.preload, ask: part.ask };
}

interface LateMenuProps {
  label: string;
  menu: MenuFile;
  /** What the button shows. */
  children: ReactNode;
  wrapClass: string;
  buttonClass?: string;
}

/**
 * A menu whose file is asked for as the first screen is drawn, or as it is pressed (bundle budget). Its button is there
 * from the start and stays; pressed before the menu has loaded, it opens the menu as soon as it has.
 */
export function LateMenu({ label, menu: { Menu, fetch, ask }, children, wrapClass, buttonClass }: LateMenuProps) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  // Once pressed it stays: a dialog opened from the menu goes on after the menu has closed.
  const pressed = useRef(false);
  pressed.current ||= open;
  const loads = useFirstScreen() || pressed.current;
  useLayoutEffect(() => {
    let mounted = true;
    let stop: (() => void) | undefined;
    withFirstScreen(() => {
      if (mounted) stop = fetch();
    });
    return () => {
      mounted = false;
      stop?.();
    };
  }, [fetch]);
  const parts: MenuParts = { label, id: useId(), button, open, setOpen };
  return (
    <span className={wrapClass}>
      <MenuButton {...parts} className={buttonClass}>
        {children}
      </MenuButton>
      {loads && (
        <LoadingBoundary fallback={<Waiting {...parts} ask={ask} />}>
          <Menu {...parts} />
        </LoadingBoundary>
      )}
    </span>
  );
}

/**
 * In the menu's place while it loads: once the person goes on elsewhere, it must not open over what they do. While the
 * server is away it says so there.
 */
function Waiting({ button, open, setOpen, ask }: MenuParts & { ask: () => void }) {
  const server = useSyncExternalStore(onTrouble, getServer);
  useEffect(() => {
    if (open) ask();
  }, [ask, open]);
  // Layout effect: it no longer listens when the menu, just arrived, takes the focus.
  useLayoutEffect(() => {
    const elsewhere = (e: Event) => {
      if (!button.current?.contains(e.target as Node)) setOpen(false);
    };
    const escape = (e: KeyboardEvent) => {
      if (!composing(e) && e.key === "Escape") setOpen(false);
    };
    document.addEventListener("keydown", escape);
    document.addEventListener("pointerdown", elsewhere);
    document.addEventListener("focusin", elsewhere);
    return () => {
      document.removeEventListener("keydown", escape);
      document.removeEventListener("pointerdown", elsewhere);
      document.removeEventListener("focusin", elsewhere);
    };
  }, [button, setOpen]);
  return (
    <span className={open && server ? "menu-waits" : undefined} role="status">
      {open && server && S.app[server]}
    </span>
  );
}
