import { useCallback, useState } from "react";
import { S } from "@cadenza/strings";

/** The room between the last whole row and the line in the sidebar. */
const GAP = 8;

/**
 * In the sidebar the line ends the list as the window's edge would: a row that would show only in part is covered whole,
 * by the line's own background. Returns what stops it.
 */
function coverPartRows(line: HTMLElement, list: Element): () => void {
  const fit = () => {
    const foot = line.getBoundingClientRect().top;
    const tops = [...list.querySelectorAll("li, h2, p, button")]
      .filter((el) => !el.closest(".lib-away"))
      .map((el) => el.getBoundingClientRect())
      .filter((box) => box.top < foot - GAP && box.bottom > foot - GAP)
      .map((box) => box.top);
    line.parentElement?.style.setProperty("--cover", `${foot - Math.min(foot - GAP, ...tops)}px`);
  };
  fit();
  // Capturing: also when it is a box around the rows that scrolls. A fold or new rows change the list without a scroll.
  list.addEventListener("scroll", fit, { capture: true, passive: true });
  const rows = new MutationObserver(fit);
  rows.observe(list, { childList: true, subtree: true });
  window.addEventListener("resize", fit);
  return () => {
    list.removeEventListener("scroll", fit, { capture: true });
    rows.disconnect();
    window.removeEventListener("resize", fit);
  };
}

/**
 * Says at the foot of the screen that the server is away. It lies over the list, so no row moves when it comes, and the
 * list gets as much room after its last row. When it goes that room stays, or a list scrolled to its end would move.
 */
export function AwayLine({ away, onRetry }: { away: boolean; onRetry: () => void }) {
  const [room, setRoom] = useState(0);
  const shown = useCallback((line: HTMLElement | null) => {
    if (!line) return;
    const measure = () => setRoom(line.offsetHeight);
    measure();
    const side = line.closest(".side-list");
    const uncover = side && coverPartRows(line, side);
    // Another width or text size gives it another height.
    const size = typeof ResizeObserver === "function" ? new ResizeObserver(measure) : undefined;
    size?.observe(line);
    return () => {
      size?.disconnect();
      uncover?.();
    };
  }, []);
  return (
    <div className="lib-away" style={room ? { height: `calc(${room}px + var(--foot))` } : undefined}>
      <div className="lib-foot" role="status">
        {away && (
          <p ref={shown} className="lib-offline">
            Can't reach the server. Showing what was loaded before.{" "}
            <button type="button" className="linkbtn" onClick={onRetry}>
              {S.library.retry}
            </button>
          </p>
        )}
      </div>
    </div>
  );
}
