// Which question the bar names while you scroll by hand: the one on screen, without jumping between two close together.

import { stepOpen, type Asked } from "./order.ts";

/** A question's card, in pixels from the top of what you see. */
export interface SeenCard {
  id: string;
  top: number;
  bottom: number;
}

/** What you see of the page, and the line in it you read at (readingLine). */
interface Seen {
  height: number;
  line: number;
}

/** A card counts as on screen with this much of it in view, or all of a smaller one. */
const ENOUGH = 80;

/** Another card must be this much nearer to the line you read at before it is named. */
const CLEARLY = 24;

/** The question you went to stays named until it moved by this part of the screen. */
const AWAY = 1 / 4;

/** Follows the questions while you scroll. `was` is the one you were at when you left: it is named again when you come back. */
export function followQuestions(was?: string) {
  let at: string | undefined;
  /** The question you went to yourself, where it was then, and whether you touched the page since. */
  let held: { id: string; top?: number; touched?: boolean } | undefined;
  return {
    /** An arrow, the list or a tap took you to this one. */
    goTo(id: string): void {
      at = id;
      held = { id };
      was = undefined;
    },
    /** You move the page yourself from now on; until then it was only brought back to where you were. */
    touched(): void {
      if (was && at === was) held = { id: was };
      if (held) held.touched = true;
      was = undefined;
    },
    /** The question to name now. With none on screen it is still the last one. */
    look(cards: readonly SeenCard[], { height, line }: Seen): string | undefined {
      const seen = cards.filter((c) => c.bottom > c.top && inside(c, height) >= Math.min(ENOUGH, c.bottom - c.top));
      if (held) {
        const { id } = held;
        const card = cards.find((c) => c.id === id);
        if (card) {
          held.top ??= card.top;
          if (seen.includes(card) && Math.abs(card.top - held.top) < height * AWAY) return at;
          // Not there and not touched: its page is still opening. Else you left that page, or it was taken back.
        } else if (!held.touched) return at;
        held = undefined;
      }
      if (was && seen.some((c) => c.id === was)) return (at = was);
      const far = (c: SeenCard) => Math.max(c.top - line, line - c.bottom, 0);
      const now = seen.find((c) => c.id === at);
      const nearest = seen.reduce<SeenCard | undefined>((a, b) => (a && far(a) <= far(b) ? a : b), undefined);
      if (nearest && !(now && far(now) <= far(nearest) + CLEARLY)) at = nearest.id;
      return at;
    },
  };
}

function inside({ top, bottom }: SeenCard, height: number): number {
  return Math.min(bottom, height) - Math.max(top, 0);
}

/**
 * Where an arrow goes: on from the question the bar names. One you have not been to is still to come, also when it is on
 * screen, so Next doesn't pass it by: the first one while you have been at none, and the one the page moved to once the
 * one you were at is done.
 */
export function stepTo(asked: readonly Asked[], current: string | undefined, named: string | undefined, dir: 1 | -1): string | undefined {
  const open = (id: string | undefined) => asked.some((a) => a.q.id === id && a.state === "open");
  if (dir > 0 && current !== undefined && !open(current) && open(named)) return named;
  const first = current === undefined && named === asked.find((a) => a.state === "open")?.q.id;
  return stepOpen(asked, first ? undefined : named, dir);
}
