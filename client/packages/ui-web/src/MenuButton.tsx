import type { ReactNode, RefObject } from "react";

/** What a menu's button and its popup share. */
export interface MenuParts {
  /** The button's and the menu's accessible name, e.g. "More". */
  label: string;
  /** The popup's id. */
  id: string;
  button: RefObject<HTMLButtonElement | null>;
  open: boolean;
  setOpen: (open: boolean) => void;
}

interface MenuButtonProps extends MenuParts {
  children: ReactNode;
  className?: string;
  title?: string;
  tabIndex?: number;
}

/** The button of a menu, apart from the menu: it can be on the page, and be pressed, before the menu has loaded. */
export function MenuButton({ label, id, button, open, setOpen, children, className = "ibtn", title, tabIndex }: MenuButtonProps) {
  return (
    <button
      ref={button}
      type="button"
      className={className}
      aria-label={label}
      title={title}
      tabIndex={tabIndex}
      aria-haspopup="menu"
      aria-expanded={open}
      aria-controls={open ? id : undefined}
      // The second click of a double click never closes it, also while the menu, which sees to that, still loads.
      onClick={(e) => setOpen(!open || e.detail > 1)}
    >
      {children}
    </button>
  );
}
