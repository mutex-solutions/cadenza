import type { ReactNode } from "react";
import "./cornerNote.css";

interface Props {
  label: string;
  /** Lets another notice go first. */
  waits?: boolean;
  children: ReactNode;
}

/** A notice that comes by itself: it lies in a corner over the page, so nothing on the page moves, and takes no focus. */
export function CornerNote({ label, waits, children }: Props) {
  return (
    <section className={`corner-note${waits ? " waits" : ""}`} aria-label={label}>
      {children}
    </section>
  );
}
