/** One row of the Share sheet: a line, a smaller one, and what stands at its end. With onOpen the whole row leads on. */
import type { ReactNode } from "react";
import { wrapLine } from "@cadenza/app-state";
import { Icon } from "@cadenza/ui-web";

export function Cell({
  line,
  more,
  danger,
  disabled,
  onOpen,
  apart,
  children,
}: {
  line: ReactNode;
  more?: ReactNode;
  danger?: boolean;
  disabled?: boolean;
  onOpen?: () => void;
  /** The arrow is drawn by the list row, after a button of its own. */
  apart?: boolean;
  children?: ReactNode;
}) {
  const text = (
    <span className="tx">
      <span className={danger ? "danger" : undefined}>{line}</span>
      {more ? <small>{typeof more === "string" ? wrapLine(more) : more}</small> : null}
    </span>
  );
  if (!onOpen)
    return (
      <div className="cell">
        {text}
        {children}
      </div>
    );
  return (
    <button type="button" className="cell" disabled={disabled} onClick={onOpen}>
      {text}
      {!apart && (
        <span className="cell-end">
          {children}
          <Arrow />
        </span>
      )}
    </button>
  );
}

export const Arrow = () => (
  <span className="chev">
    <Icon name="chev" size={18} />
  </span>
);
