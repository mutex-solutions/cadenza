import { WIDTHS, type Width } from "./width.ts";

/** Two edges that move apart, with the lines of a page between them. */
const EDGES: Record<Width, string> = {
  normal: "M8 5v14M16 5v14",
  medium: "M5 5v14M19 5v14M9 12h6",
  full: "M2 5v14M22 5v14M6 12h12M8.5 9.5L6 12l2.5 2.5M15.5 9.5L18 12l-2.5 2.5",
};

/** Steps the artifact through Normal, Medium and Full; it shows the one you have. */
export function WidthButton({ width, said, onNext }: { width: Width; said: string; onNext: () => void }) {
  return (
    <>
      <button
        type="button"
        className="ibtn cz-width"
        aria-label={`Width: ${WIDTHS[width]}`}
        aria-keyshortcuts="Shift+W"
        title={`Width: ${WIDTHS[width]} · shift W`}
        onClick={onNext}
      >
        <svg width={18} height={18} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={2} strokeLinecap="round" aria-hidden>
          <path d={EDGES[width]} />
        </svg>
        <span>{WIDTHS[width]}</span>
      </button>
      <span className="sr-only" role="status">
        {said}
      </span>
    </>
  );
}
