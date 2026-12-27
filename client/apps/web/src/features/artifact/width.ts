import { useLayoutEffect, useState, type RefObject } from "react";
import { flushSync } from "react-dom";
import { makePref } from "../../app/prefs.ts";
import { useNarrow } from "../../app/useNarrow.ts";
import { keepPlace } from "./keepPlace.ts";
import "./width.css";

export type Width = "normal" | "medium" | "full";

/** The widths in the order the button steps through them, with their names on screen. */
export const WIDTHS: Record<Width, string> = { normal: "Normal", medium: "Medium", full: "Full" };
const ORDER = Object.keys(WIDTHS) as Width[];

/**
 * How wide every artifact shows in this browser. Yours alone: nothing an agent posts can change it.
 *
 * @internal Exported for its tests.
 */
export const widthPref = makePref<Width>("cadenza.width", "normal", (raw) => ORDER.includes(raw as Width), "manual");

function next(w: Width): Width {
  return ORDER[(ORDER.indexOf(w) + 1) % ORDER.length] as Width;
}

/** Normal's width in rem, as in artifact.css. */
const NORMAL_REM = 44;

/** Whether there is more room beside the sidebar than Normal takes. */
function useRoom(column: RefObject<HTMLElement | null>, shown: boolean): boolean {
  const [room, setRoom] = useState(true);
  useLayoutEffect(() => {
    const around = column.current?.parentElement;
    if (!around || typeof ResizeObserver !== "function") return;
    const measure = () => {
      const normal = NORMAL_REM * parseFloat(getComputedStyle(document.documentElement).fontSize);
      // 0: not laid out, so nothing is known.
      setRoom(around.clientWidth === 0 || around.clientWidth > normal);
    };
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(around);
    return () => observer.disconnect();
  }, [column, shown]);
  return room;
}

/** Takes over a width chosen in another tab of this browser: on opening an artifact, and while one is open. */
function useOtherTabs(column: RefObject<HTMLElement | null>): void {
  useLayoutEffect(() => {
    widthPref.reload();
    const listen = (e: StorageEvent) => {
      if (e.key === null || e.key === widthPref.key) keepPlace(column.current, () => flushSync(() => widthPref.reload()));
    };
    window.addEventListener("storage", listen);
    return () => window.removeEventListener("storage", listen);
  }, [column]);
}

/**
 * The chosen width, the step to the next one, and what a screen reader hears after that step. There is no step where
 * the artifact has no room to grow. `shown`: the column is on the page.
 */
export function useWidth(
  column: RefObject<HTMLElement | null>,
  shown: boolean,
): { width: Width; said: string; widen: (() => void) | undefined } {
  const width = widthPref.use();
  const narrow = useNarrow();
  const room = useRoom(column, shown);
  useOtherTabs(column);
  const [said, setSaid] = useState("");
  const widen = () => {
    const to = next(width);
    // Drawn at once, so the lines you were reading can be put back where they were.
    keepPlace(column.current, () => flushSync(() => widthPref.set(to)));
    setSaid(`Width: ${WIDTHS[to]}`);
  };
  return { width, said, widen: room && !narrow ? widen : undefined };
}
