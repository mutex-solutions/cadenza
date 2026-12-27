/** The words at a link to somebody's artifact: what it offers, and why it lets you not in. */
import { invitationWords } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";

/** Who shares what, never its title: the server names that only once you are in. */
export function doorWords(it: SharedItem): { title: string; from: string; may: string } {
  const { from } = it;
  return {
    ...invitationWords(it),
    from: S.door.on(from.handle, from.server),
  };
}

/** For who has the artifact already with less than the link gives: accepting it changes nothing. */
export function haveWords({ from }: SharedItem): { title: string; how: string } {
  return { title: S.door.have, how: S.door.haveHow(from.name.trim() || (from.handle ? `@${from.handle}` : "the owner")) };
}

/** Why the link lets this account not in, or undefined for a failure that may pass (offline, too many tries). */
export function doorClosed(e: unknown): { title: string; how: string } | undefined {
  if (!(e instanceof ApiError)) return undefined;
  const closed: Record<string, { title: string; how: string }> = {
    used: { title: S.door.used, how: S.door.usedHow },
    off: { title: S.door.off, how: S.door.offHow },
    other_address: { title: S.door.other, how: S.door.otherHow },
    too_many: { title: S.door.full, how: S.door.fullHow },
  };
  if (e.reason) return closed[e.reason];
  if (e.kind === "not_found") return { title: S.door.gone, how: S.door.goneHow };
  // The one refusal without a reason: the link is to your own artifact.
  return e.kind === "invalid" ? { title: S.door.own, how: S.door.ownHow } : undefined;
}
