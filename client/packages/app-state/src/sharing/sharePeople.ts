/** The people who can open an artifact itself: how each is named and came, giving it to more, their role, and Remove. */
import { type Client, type SyncEngine, serverNow } from "@cadenza/app-transport";
import type { ArtifactSharing, SentCopy, ShareLink, SharedWith, SharePersonChanged } from "@cadenza/app-transport/api";
import type { NameLine } from "../names/nameLine.ts";
import type { PeopleList } from "../people/peopleList.ts";
import { unbroken } from "../exactFormat.ts";
import { endsAfter, endsIn } from "./publish.ts";
import { personCopies } from "./destinations.ts";
import { publicPages } from "./publicPages.ts";
import { giveEach, type SendResult } from "./sendCopies.ts";
import { shareLinkState, type ShareChoices, type ShareRole } from "./shareLinks.ts";
import { personLabel } from "./wording.ts";

type Caller = Pick<Client, "call">;

const HOUR = 3_600_000;
const DAY = 24 * HOUR;

/** How long an invitation waits: 30 days is the most a server takes. The moment is for one before 0.3.23, an hour less as clocks differ. */
const inviteEnds = (days: ShareChoices["days"]) => (days && days < 30 ? endsIn(days) : { ends_at: endsAfter(30) - HOUR, ends_in_days: 30 });

/** Opens the artifact itself to everybody in the field, once they accept. */
export function giveOriginal(
  client: Caller,
  people: PeopleList,
  { id, choices, line }: { id: string; choices: Pick<ShareChoices, "role" | "days">; line: NameLine },
): Promise<SendResult | undefined> {
  return giveEach(
    client,
    people,
    { hostId: "", chosen: "", line },
    {
      // Given again with the same role, nothing changes and nothing goes out.
      twice: false,
      give: async (box, as) => {
        const body = { to: box.name, role: choices.role, ...inviteEnds(choices.days), ...as };
        const { no_mail } = await client.call("share-give", { params: { id }, body });
        return { no_mail };
      },
    },
  );
}

/** Whom a share for one person went to. to: "" is whoever takes the link. lost: the answer is missing, so it may have arrived. */
export interface OneGiven {
  to: string;
  lost?: boolean;
}

export const oneGiven = ({ sent, lost }: SendResult): OneGiven | undefined => {
  const [to] = sent;
  const [maybe] = lost ?? [];
  return to ? { to } : maybe ? { to: maybe, lost: true } : undefined;
};

const ELSE = "Press Change to invite someone else.";

/** What is still possible when it is for one person: sending and the link let in one together, not one each. */
export function onePersonRoom(people: PeopleList, given?: OneGiven): { line: string; send: boolean; copy: boolean } {
  const names = people.next();
  if (!given) {
    const line = names.length > 1 ? "This is for one person. Remove one, or turn “Only for one person” off." : "";
    return { line, send: !line, copy: true };
  }
  const { to, lost } = given;
  if (!to) return { line: `This link is for one person. ${ELSE}`, send: false, copy: true };
  if (!lost) return { line: `Invited ${to}. ${ELSE}`, send: false, copy: false };
  const same = names.every((n) => n.toLowerCase() === to.toLowerCase());
  return { line: same ? "" : `${to} may already have it, and it's for one person. ${ELSE}`, send: same, copy: false };
}

/** What share-person-set names a person by: their account, or the link an address was sent. */
export const personKey = (p: SharedWith): string => p.person?.id || p.link_id || "";

export const sharedName = (p: SharedWith): string => (p.person ? personLabel(p.person) : p.to || "Someone");

const two = (n: number): string => String(n).padStart(2, "0");

/** "today 18:05", "yesterday 18:05", "24 Dec", "24 Dec 2025", on this device's clock. */
function whenText(at: number, now: number = serverNow()): string {
  const d = new Date(at);
  const start = (ms: number) => new Date(ms).setHours(0, 0, 0, 0);
  const days = Math.round((start(now) - start(at)) / DAY);
  if (days === 0 || days === 1) return `${days ? "yesterday" : "today"} ${two(d.getHours())}:${two(d.getMinutes())}`;
  const year = d.getFullYear() === new Date(now).getFullYear() ? undefined : ("numeric" as const);
  return d.toLocaleDateString("en-GB", { day: "numeric", month: "short", year });
}

/** The way they came: the link by its name, the address it was sent to, or that you chose them. */
function wayOf(p: SharedWith, links: readonly ShareLink[]): string {
  if (p.came_by !== "link") return p.to ?? (p.came_by ? "invited by you" : "");
  const link = links.find((l) => l.id === p.link_id);
  return link?.name ? `joined via “${link.name}”` : link ? "joined via a link" : "joined via a deleted link";
}

/**
 * The line under a person: "@hoa · joined via “Customer” · today 18:05". The owner also sees who is invited. Without the
 * links it leaves out how they came, where the page says that already.
 */
export function sharedPersonLine(p: SharedWith, links?: readonly ShareLink[], now: number = serverNow()): string {
  const handle = p.person?.handle && p.person.name ? `@${p.person.handle}` : "";
  const when = p.at ? unbroken(whenText(p.at, now)) : "";
  if (p.state !== "in") {
    const invited = links ? `Invited ${when}`.trim() : when;
    return [handle, invited, p.taken_down && "taken down"].filter(Boolean).join(" · ");
  }
  return [handle, links && wayOf(p, links), when, p.closed && "account suspended"].filter(Boolean).join(" · ");
}

/** "Shared with 3 · 1 invited · 2 links", "" when nobody has it and no link was made. */
function sharedCount({ people, links }: Pick<ArtifactSharing, "people" | "links">, now: number = serverNow()): string {
  const come = people.filter((p) => p.state === "in" && !p.closed).length;
  const invited = people.filter((p) => p.state === "invited").length;
  const open = links.filter((l) => shareLinkState(l, now) === "active").length;
  const parts = [
    come && `Shared with ${come}`,
    invited && `${invited} invited`,
    open && unbroken(`${open} ${open === 1 ? "link" : "links"}`),
    !open && links.length && "no active links",
  ];
  return parts.filter(Boolean).join(" · ");
}

/** The row in Share that leads to who can see it, also when only pages or copies are out: "1 public page · 2 copies sent". */
export function outCount(s: Pick<ArtifactSharing, "people" | "links">, copies: readonly SentCopy[], now: number = serverNow()): string {
  const { active, shut } = publicPages(copies);
  const pages = active.length + shut.length;
  const privateCopies = personCopies(copies);
  const links = privateCopies.filter((c) => c.audience === "link").length;
  const sent = privateCopies.length - links;
  const others = [
    pages && `${pages} public ${pages === 1 ? "page" : "pages"}`,
    sent && `${sent} ${sent === 1 ? "copy" : "copies"} sent`,
    links && `${links} copy ${links === 1 ? "link" : "links"}`,
  ];
  return sharedCount(s, now) || others.filter(Boolean).join(" · ");
}

/** The link that is reset when this person goes: the one they came by, while it is there. */
export const linkToRenew = (p: SharedWith, links: readonly ShareLink[]): ShareLink | undefined =>
  p.came_by === "link" ? links.find((l) => l.id === p.link_id && l.state !== "taken_down") : undefined;

/** Everything Remove says. */
export function removePersonWords(p: SharedWith, link?: ShareLink) {
  const who = sharedName(p);
  const renew = link && {
    title: `Also reset ${link.name ? `“${link.name}”` : "the link"}`,
    line: link.one_person ? "The old link stops working. The new one is for one person." : "The old link stops working.",
  };
  if (p.state !== "in") {
    return {
      title: "Revoke invitation?",
      line: `${who} won't be able to accept it.`,
      row: "Revoke invitation",
      note: "",
      action: "Revoke",
      done: "Invitation revoked",
      renew,
    };
  }
  return {
    title: `Remove ${who}?`,
    line: "They'll lose access and can't rejoin by link.",
    note: "They may have kept what they saw.",
    row: "Remove",
    action: "Remove",
    done: `Removed ${who}`,
    renew,
  };
}

type PersonChange = { role: ShareRole } | { removed: true; renew_link?: boolean };

/** Changes what somebody may do, or lets them out. After renew_link the answer includes the new link. */
export function setSharePerson(client: Caller, id: string, person: string, change: PersonChange): Promise<SharePersonChanged> {
  return client.call("share-person-set", { params: { id, person }, body: change });
}

export interface SharingWatch {
  reload: () => Promise<void>;
  /** A link as a change of it answered: in force at once. */
  put: (link: ShareLink) => void;
  dropLink: (id: string) => void;
  /** Somebody as a change of them answered; key as personKey gives it. */
  putPerson: (key: string, now: SharedWith) => void;
  dropPerson: (key: string) => void;
  stop: () => void;
}

/** Reads who can see an artifact, and again when that changes while it is on screen. */
export function watchSharing(
  { client, id, onChange }: { client: Caller; id: string; onChange: SyncEngine["onChange"] },
  { loaded, failed }: { loaded: (sharing: ArtifactSharing) => void; failed: (error: unknown) => void },
): SharingWatch {
  let live = true;
  let latest = 0;
  let answered = 0;
  let sharing: ArtifactSharing | undefined;
  const reload = async () => {
    const request = ++latest;
    try {
      const read = await client.call("sharing", { params: { id } });
      if (!live || request !== latest) return;
      answered = request;
      sharing = read;
      loaded(read);
    } catch (e) {
      if (!live || request !== latest) return;
      answered = request;
      failed(e);
    }
  };
  void reload();
  const unsubscribe = onChange((event) => {
    if (!event || (event.kind === "sharing.changed" && event.thread === id)) void reload();
  });
  const change = (how: (now: ArtifactSharing) => Partial<ArtifactSharing>) => {
    if (!live || !sharing) return;
    sharing = { ...sharing, ...how(sharing) };
    loaded(sharing);
    // A read begun before would bring the old back, but may have had other news: another takes its place.
    if (answered < latest) void reload();
  };
  return {
    reload,
    put: ({ address: _, ...link }) =>
      change(({ links }) => ({
        links: links.some((l) => l.id === link.id) ? links.map((l) => (l.id === link.id ? link : l)) : [link, ...links],
      })),
    dropLink: (id) => change(({ links }) => ({ links: links.filter((l) => l.id !== id) })),
    putPerson: (key, now) => change(({ people }) => ({ people: people.map((p) => (personKey(p) === key ? now : p)) })),
    dropPerson: (key) => change(({ people }) => ({ people: people.filter((p) => personKey(p) !== key) })),
    stop: () => {
      live = false;
      unsubscribe();
    },
  };
}
