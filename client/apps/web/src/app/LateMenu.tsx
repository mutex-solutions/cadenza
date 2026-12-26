import { Suspense, useId, useLayoutEffect, useRef, useState, type ComponentType, type ReactNode } from "react";
import { MenuButton, type MenuParts } from "@cadenza/ui-web";

interface LateMenuProps {
  label: string;
  /** The menu itself, made with app/lazy.ts. */
  menu: ComponentType<MenuParts>;
  /** What the button shows. */
  children: ReactNode;
  wrapClass: string;
  buttonClass?: string;
}

/**
 * A menu that loads just after the page shows (bundle budget). Its button is there from the start and stays; pressed
 * before the menu has loaded, it opens the menu as soon as it has.
 */
export function LateMenu({ label, menu: Menu, children, wrapClass, buttonClass }: LateMenuProps) {
  const [open, setOpen] = useState(false);
  const button = useRef<HTMLButtonElement>(null);
  const parts: MenuParts = { label, id: useId(), button, open, setOpen };
  return (
    <span className={wrapClass}>
      <MenuButton {...parts} className={buttonClass}>
        {children}
      </MenuButton>
      <Suspense fallback={<Waiting {...parts} />}>
        <Menu {...parts} />
      </Suspense>
    </span>
  );
}

/** In the menu's place while it loads: once the person goes on elsewhere, it must not open over what they do. */
function Waiting({ button, setOpen }: MenuParts) {
  // Layout effect: it no longer listens when the menu, just arrived, takes the focus.
  useLayoutEffect(() => {
    const elsewhere = (e: Event) => {
      if (!button.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", elsewhere);
    document.addEventListener("focusin", elsewhere);
    return () => {
      document.removeEventListener("pointerdown", elsewhere);
      document.removeEventListener("focusin", elsewhere);
    };
  }, [button, setOpen]);
  return null;
}
