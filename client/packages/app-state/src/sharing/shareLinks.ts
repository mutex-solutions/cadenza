/** The links that let people into an artifact itself: what each does now, its words, and one link for each press. */
import { ApiError, type Client, PlainError, serverNow } from "@cadenza/app-transport";
import type { ShareLink, ShareLinkSetInput, SharedWith } from "@cadenza/app-transport/api";
import { dayText, madeDay, unbroken } from "../exactFormat.ts";
import { newId } from "../artifact/newId.ts";
import { endLine, offLine, unanswered } from "./publicPages.ts";
import { endsAfter, endsIn, type PageDays } from "./publish.ts";
import { personLabel } from "./wording.ts";

type Caller = Pick<Client, "call">;

/** What a person may do with somebody else's artifact. */
export type ShareRole = "view" | "edit";

/** What is chosen before giving, for people and for a link. */
export interface ShareChoices {
  role: ShareRole;
  /** Days until nobody new can come; 0 is never. */
  days: PageDays;
  onePerson: boolean;
  /** The link's; only its owner sees it. */
  name: string;
}

export const SHARE_START: ShareChoices = { role: "view", days: 7, onePerson: false, name: "" };

export const roleLabel = (role: string): string => (role === "edit" ? "Can edit" : "Can view");
const mayWord = (role: string): string => unbroken(role === "edit" ? "can edit" : "can view");
const lower = (line: string): string => line.charAt(0).toLowerCase() + line.slice(1);

// At double text size a whole unbroken expiry can split a word. Keep only the number and unit together.
function expiry(at: number | undefined, now: number): string {
  return lower(endLine(at, now)).replace(/ (\S+)$/, "\u00a0$1");
}

/** The choices in force, or what holds for a link: "Can view", "expires in 7 days · anyone with the link". */
export function shareChoicesLine(c: ShareChoices, now: number = serverNow()): { line: string; more: string } {
  return heldBy(c.role, endsAfter(c.days, now), c.onePerson, c.name.trim(), now);
}

export function linkHolds(l: ShareLink, now: number = serverNow()): { line: string; more: string } {
  // The status above this row already says the date.
  const state = shareLinkState(l, now);
  const skip = state === "used" || (state === "active" && l.ends_at);
  return heldBy(l.role, skip ? null : l.ends_at, !!l.one_person, "", now);
}

/** endsAt: null leaves the end out, undefined is never. */
function heldBy(role: string, endsAt: number | null | undefined, one: boolean, name: string, now: number) {
  const end = endsAt === null ? "" : expiry(endsAt, now);
  const more = [name && `“${name}”`, end, unbroken(one ? "one person" : "anyone with the link")].filter(Boolean).join(" · ");
  return { line: roleLabel(role), more };
}

export type ShareLinkState = "active" | "used" | "off" | "ended" | "taken_down";

const STATES: Record<string, ShareLinkState> = { open: "active", used: "used", ended: "ended", taken_down: "taken_down" };

export const shareLinkLabels: Record<ShareLinkState, string> = {
  active: "Active",
  used: "Used",
  off: "Off",
  ended: "Expired",
  taken_down: "Taken down",
};

/** Whether a link lets people in. It can end while the list is open, so the clock counts too. */
export function shareLinkState(l: ShareLink, now: number = serverNow()): ShareLinkState {
  const state = STATES[l.state] ?? "off";
  // A later end opens it for nobody: only a reset does.
  if (state === "ended" && l.used_by) return "used";
  return state === "active" && l.ends_at && l.ends_at <= now ? "ended" : state;
}

/** Newest first: those that let people in, and the others. */
export function shareLinks(links: readonly ShareLink[], now: number = serverNow()): { active: ShareLink[]; shut: ShareLink[] } {
  const all = [...links].sort((a, b) => b.created_at - a.created_at);
  return {
    active: all.filter((l) => shareLinkState(l, now) === "active"),
    shut: all.filter((l) => shareLinkState(l, now) !== "active"),
  };
}

export const shareLinkTitle = (l: ShareLink): string => l.name || (l.one_person ? "Link for one person" : "Link");

/** People who joined via this link and still have access. */
export const cameBy = (l: Pick<ShareLink, "id">, people: readonly SharedWith[]): SharedWith[] =>
  people.filter((p) => p.state === "in" && p.link_id === l.id);

const names = (people: readonly SharedWith[]): string => {
  const [only] = people;
  return people.length === 1 && only?.person ? personLabel(only.person) : `${people.length} people`;
};

/** The line under a link in the list: "can view · Hoa joined · expires in 6 days". One without a name also says its day. */
export function shareLinkLine(l: ShareLink, people: readonly SharedWith[], now: number = serverNow()): string {
  const came = cameBy(l, people);
  const active = shareLinkState(l, now) === "active";
  const end = l.ends_at && active ? expiry(l.ends_at, now) : "";
  return [
    mayWord(l.role),
    active && l.one_person && unbroken("one person"),
    came.length > 0 && `${names(came)} joined`,
    end,
    !l.name && `created ${unbroken(madeDay(l.created_at, now))}`,
  ]
    .filter(Boolean)
    .join(" · ");
}

/** What a link's state means for new people. */
export function shareLinkStateLine(l: ShareLink, now: number = serverNow()): string {
  const expired = !!l.ends_at && l.ends_at <= now;
  switch (shareLinkState(l, now)) {
    case "active": {
      const who = l.one_person ? "Only the first person to accept can join" : "Anyone with the link can join";
      return l.ends_at ? `${who}. Expires ${unbroken(dayText(l.ends_at, now))}.` : `${who}.`;
    }
    case "off":
      if (!l.used_by) return offLine(expired);
      return expired ? "Turn it on, reset the link and set a later expiry." : "Turn it on and reset the link to let one more person join.";
    case "used":
      // A reset keeps the end and the switch: one that has also expired needs a later date.
      return expired ? "Reset the link and set a later date to let one more person join." : "Reset the link to let one more person join.";
    case "ended":
      return "Set a later date and the same link works again.";
    case "taken_down":
      return "Taken down by an admin after a report.";
  }
}

/**
 * Who stays when a share link is reset or deleted, or "" when nobody joined by it. Only the two popups of a share link
 * say it: a public page has readers, nobody to remove.
 */
export function staysLine(came: readonly SharedWith[]): string {
  const [only] = came;
  if (!only) return "";
  return came.length === 1 && only.person ? `${personLabel(only.person)} ${unbroken("won't be removed.")}` : "No one will be removed.";
}

const HOUR = 3_600_000;
const DAY = 24 * HOUR;

/** Whether an open link is what these choices would make: for as many days from when it was made, with at least half of them left. */
function fits(l: ShareLink, c: ShareChoices): boolean {
  if (l.role !== c.role || !!l.one_person !== c.onePerson || (l.name ?? "") !== c.name.trim()) return false;
  // Two people could be meant by the same choices, and only the first gets in.
  if (c.onePerson && !c.name.trim()) return false;
  if (!c.days || !l.ends_at) return !c.days && !l.ends_at;
  return Math.abs(l.ends_at - endsAfter(c.days, l.created_at)) < HOUR && l.ends_at - serverNow() >= (c.days * DAY) / 2;
}

// All the link buttons write to one clipboard, even across visits to Share.
let latestCopy = 0;

/** Start at the press. Check before copying and again before announcing it or opening the link. */
export function beginLinkCopy() {
  const press = ++latestCopy;
  const current = () => press === latestCopy;
  return {
    current,
    cancel: () => {
      if (current()) latestCopy++;
    },
  };
}

/** Makes links. A press that got no answer and the next one with the same choices ask for the same link. */
export class LinkMaker {
  private press: { what: string; id: string } | undefined;

  constructor(private readonly client: Caller) {}

  /** The last press got no answer, so its link may be there. */
  get unsure(): boolean {
    return !!this.press;
  }

  /** The newest open link with these choices, else a new one; its address with it either way. */
  async copy(artifactId: string, c: ShareChoices, links: readonly ShareLink[], as?: string): Promise<{ link: ShareLink; made: boolean }> {
    const there = shareLinks(links).active.find((l) => fits(l, c));
    return there
      ? { link: await linkAddress(this.client, there.id), made: false }
      : { link: await this.make(artifactId, c, as), made: true };
  }

  async make(artifactId: string, c: ShareChoices, as?: string): Promise<ShareLink> {
    const name = c.name.trim();
    const what = JSON.stringify([artifactId, c.role, c.days, c.onePerson, name]);
    if (this.press?.what !== what) this.press = { what, id: newId() };
    const { id } = this.press;
    try {
      const made = await this.client.call("share-link-create", {
        params: { id: artifactId },
        body: {
          role: c.role,
          one_person: c.onePerson || undefined,
          name: name || undefined,
          ...endsIn(c.days),
          send_id: id,
          as: as || undefined,
        },
      });
      this.press = undefined;
      // A retry can return a link that has since closed.
      return activeAddress(made);
    } catch (e) {
      // Any other answer is final: made and then deleted, or refused. Only a lost one may stand for a link.
      if (!unanswered(e)) this.press = undefined;
      throw e;
    }
  }
}

/** Inspecting and renewing also work on a closed link. */
export const readLinkAddress = (client: Caller, id: string): Promise<ShareLink> => client.call("share-link-address", { params: { id } });

/** Check at the press, not just when the list or address was shown. */
export async function linkAddress(client: Caller, id: string, shown?: string): Promise<ShareLink> {
  return activeAddress(await readLinkAddress(client, id), shown);
}

function activeAddress(link: ShareLink, shown?: string): ShareLink {
  if (shareLinkState(link) !== "active" || !link.address) throw new PlainError("This link is no longer active.");
  if (shown && shown !== link.address) throw new PlainError("The link changed. Open it again.");
  return link;
}

export const setShareLink = (client: Caller, id: string, change: ShareLinkSetInput): Promise<ShareLink> =>
  client.call("share-link-set", { params: { id }, body: change });

export const deleteShareLink = (client: Caller, id: string): Promise<void> => client.call("share-link-delete", { params: { id } });

/** Resets a link. Asking twice with the same old link resets it only once. */
export async function renewShareLink(client: Caller, id: string): Promise<ShareLink> {
  // Unreadable after the server lost its key: then any words will do for the old link.
  const old = await readLinkAddress(client, id).catch((e: unknown) => {
    if (e instanceof ApiError && e.kind === "conflict") return undefined;
    throw e;
  });
  const ask = () => client.call("share-link-renew", { params: { id }, body: { address: old?.address ?? "" } });
  try {
    return await ask();
  } catch (e) {
    if (unanswered(e)) return ask();
    throw e;
  }
}
