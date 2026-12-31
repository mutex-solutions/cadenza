/** Settings → Notifications → Preview: one choice of three, each with an example of its real words. */
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { titleCarriers } from "./relay.ts";

export type Shows = "nothing" | "who" | "everything";

export interface ShowsChoice {
  value: Shows;
  label: string;
  /** What a lock screen then says of a question, as the server words it. */
  example: { title: string; body: string };
}

export const SHOWS_TITLE = "Preview";

const NOTHING: ShowsChoice = {
  value: "nothing",
  label: "No names",
  example: { title: "An agent asks a question", body: "Open Cadenza to see it." },
};
const CHOICES: ShowsChoice[] = [
  NOTHING,
  { value: "who", label: "Who and where", example: { title: "Claude Code asks a question", body: "On “laptop”." } },
  {
    value: "everything",
    label: "Everything",
    example: { title: "Claude Code asks on “laptop”", body: "Keep the promo field? · Checkout redesign" },
  },
];
/** A server before this choice knows private titles on and off, and has its own words for off. */
const OLDER: ShowsChoice[] = [
  NOTHING,
  {
    value: "everything",
    label: "Everything",
    example: { title: "Claude Code · laptop — Checkout redesign", body: "Has a question for you." },
  },
];

/** The choices the server that sent s can keep. */
export const showsChoices = (s: NotificationSettings): ShowsChoice[] => (s.shows === undefined ? OLDER : CHOICES);

const fromPrivate = (privateTitles: boolean): Shows => (privateTitles ? "nothing" : "everything");

const isShows = (v: unknown): v is Shows => CHOICES.some((c) => c.value === v);

/** Whether a shows more than b. */
export const showsMore = (a: Shows, b: Shows): boolean => CHOICES.findIndex((c) => c.value === a) > CHOICES.findIndex((c) => c.value === b);

/** What notifications show now; an older server says it as private titles. */
export const showsNow = (s: NotificationSettings): Shows => (isShows(s.shows) ? s.shows : fromPrivate(s.private_titles));

/** s with another choice, in the words its server knows. */
export function withShows(s: NotificationSettings, shows: Shows): NotificationSettings {
  return { ...s, ...(s.shows !== undefined && { shows }), private_titles: shows !== "everything" };
}

/**
 * What synced values make of the choice. An older app syncs only private titles, so where the two disagree that one
 * was changed last.
 */
export function syncedShows(s: NotificationSettings, shows: unknown, privateTitles: unknown): Shows {
  const now = isShows(shows) ? shows : showsNow(s);
  return typeof privateTitles === "boolean" && privateTitles !== (now !== "everything") ? fromPrivate(privateTitles) : now;
}

/** Who can read a notification on its way, in one sentence; "" when nobody can, or before the server has said how it sends. */
export function showsReaders(push: PushConfig | null | undefined): string {
  const carriers = titleCarriers(push);
  return carriers && `${carriers.charAt(0).toUpperCase()}${carriers.slice(1)} can read what a notification shows.`;
}

/** Whether a choice must wait: nobody shows more before the app can say who reads it on the way. */
export const showsWaits = (shows: Shows, push: PushConfig | null | undefined): boolean => push === undefined && shows !== "nothing";

export const SHOWS_TOAST: Record<Shows, string> = {
  nothing: "Notifications show no names",
  who: "Notifications show who and where",
  everything: "Notifications show everything",
};
