/**
 * Somebody else's artifact, opened to you as itself: whose it is, what you may do with it, and how you leave it. The
 * same words on the web and the phone. Only a server that names `share` has such artifacts.
 */
import { ApiError, type Client, type SyncEngine } from "@cadenza/app-transport";
import type { ArtifactSharing, PostView, ReplyView, SharedItem } from "@cadenza/app-transport/api";
import { answerersLine } from "../artifact/authors.ts";
import { answerSummary } from "../artifact/cards.ts";
import { newestOnly } from "../newestOnly.ts";
import { retryDelay } from "../retry.ts";
import { askServerHas, heardHas, serverHas } from "../serverFeatures.ts";
import { may, nameOf, type Owner } from "./theirRow.ts";
import { fromLabel } from "./theirLine.ts";
import { shareLinkState } from "./shareLinks.ts";

/** What you may do with somebody else's artifact. */
export interface Membership {
  role: string;
  owner: Owner;
  /** Your own agents only. Absent until a server that knows the switch answers. */
  agents?: boolean;
}

/** "Long's", "Chris'". */
const possessive = (name: string): string => (/s$/i.test(name) ? `${name}'` : `${name}'s`);

/** Under the title in a Shared with you that also holds artifacts themselves, so each row says which of the three it is. */
export function givenLine(it: SharedItem): string {
  if (it.what === "original") return fromLabel(it);
  const what = it.what === "page" ? "Public page" : "Copy";
  return [`${what} from ${nameOf(it.from)}`, it.version && `version ${it.version}`].filter(Boolean).join(" · ");
}

/** The line at the top of an opened one, in two parts: "Long's" and "you can edit". */
export function topLine({ owner, role }: Membership): { whose: string; may: string } {
  return { whose: possessive(nameOf(owner)), may: `you ${may(role)}` };
}

const KINDS: Record<string, string> = { canvas: "a note", upload: "an upload" };

/** An invitation to an artifact itself: who and what kind, never the title, and what accepting gives, as a link to one says it. */
export function invitationWords(it: SharedItem): { title: string; may: string } {
  const title = `${nameOf(it.from)} wants to share ${KINDS[it.kind] ?? "an artifact"} with you`;
  const access = it.role === "edit" ? "You can edit it and view older versions." : "You can view it, older versions too.";
  return { title, may: `${access} Everyone with access will see your name.` };
}

/**
 * Who is in an artifact. member: it is somebody else's. count: who can open it, its owner too; 1 is only the owner.
 * answering: who can answer a question in it beside you (answerersLine), "" for nobody.
 */
export interface WhoIsIn {
  /** On your own shared artifact, keep the roster for names in the text. */
  roster?: Pick<ArtifactSharing, "people" | "links">;
  member?: Membership & { people: ArtifactSharing["people"] };
  count: number;
  answering: string;
  /** How many of its share links still let people in; absent while none. */
  links?: number;
}

/** How many you invited who haven't accepted yet: they can't open it, so they aren't counted with those who can. */
export const invitedTo = (roster?: Pick<ArtifactSharing, "people">): number =>
  roster?.people.filter((p) => p.state === "invited").length ?? 0;

/** The server doesn't say which of the people a member is, so with more than one that can edit they are only counted. */
function whoAnswers({ role, owner }: ArtifactSharing, editors: ArtifactSharing["people"]): string {
  if (role === "owner")
    return answerersLine(
      editors.flatMap((p) => p.person ?? []),
      editors.length,
    );
  return role === "edit" ? answerersLine([owner], Math.max(1, editors.length)) : "";
}

/**
 * Asks who is in an artifact. Fails where the server finds it closed to you.
 * @internal Exported for its tests.
 */
export async function whoIsIn(client: Pick<Client, "call">, id: string): Promise<WhoIsIn> {
  return membershipOf(client, await client.call("sharing", { params: { id } }));
}

/** The same people and reader count whether sharing was advertised or confirmed through mentions. */
export function membershipOf(client: object, sharing: ArtifactSharing): WhoIsIn {
  const { role, owner, people, links } = sharing;
  const agents = heardHas(client, "member-agents") ? !sharing.agents_off : undefined;
  // Who is only invited, or whose account is suspended, can't open it.
  const inside = people.filter((p) => p.state !== "invited" && !p.closed);
  const answering = whoAnswers(
    sharing,
    inside.filter((p) => p.role === "edit"),
  );
  const count = 1 + inside.length;
  const open = (links ?? []).filter((l) => shareLinkState(l) === "active").length;
  return {
    ...(role === "owner"
      ? { roster: people.length ? { people, links: sharing.links } : undefined }
      : { member: { role, owner, people, agents } }),
    ...(open ? { links: open } : {}),
    count,
    answering,
  };
}

/** The people and working share links of an artifact you own, for what Delete warns about; none where the server can't share it. */
export async function sharedOut(client: Pick<Client, "call">, id: string): Promise<{ people: number; links: number }> {
  if (!(await serverHas(client, "share"))) return { people: 0, links: 0 };
  try {
    const { count, links } = await whoIsIn(client, id);
    return { people: Math.max(0, count - 1), links: links ?? 0 };
  } catch {
    return { people: 0, links: 0 };
  }
}

/** Keeps the count of who can open your artifact, and of who was invited, while it is on screen; tells nothing on a server that can't share it. */
export function watchCount(
  { client, id, onChange }: { client: Pick<Client, "call">; id: string; onChange: SyncEngine["onChange"] },
  tell: (count: number, invited: number) => void,
): () => void {
  let latest = 0;
  const ask = async () => {
    const mine = ++latest;
    const now = await serverHas(client, "share")
      .then((has) => (has ? whoIsIn(client, id) : undefined))
      .catch(() => undefined);
    if (now && mine === latest) tell(now.count, invitedTo(now.roster));
  };
  void ask();
  const stop = onChange((e) => {
    if (!e || (e.kind === "sharing.changed" && e.thread === id)) void ask();
  });
  return () => {
    latest = -1;
    stop();
  };
}

/** The server opens this artifact only in an app that shows who wrote what in it. */
export const needsUpdate = (error: unknown): boolean => error instanceof ApiError && error.reason === "needs_update";

/**
 * The same, on any server: one that can't share an artifact itself has only your own. Fails while the server can't be
 * asked, for then nobody knows whose it is. shared hears that the server can share, before it said whose this one is.
 * @internal Exported for its tests.
 */
export async function whose(client: Pick<Client, "call">, id: string, shared?: () => void): Promise<Partial<WhoIsIn>> {
  const shares = await askServerHas(client, "share").catch((e: unknown) => {
    if (e instanceof ApiError && e.kind === "not_found") return false;
    throw e;
  });
  if (shares) shared?.();
  return shares ? whoIsIn(client, id) : {};
}

/** Keep the last confirmed membership through an outage. Only the latest read may update it or schedule a retry. */
export function watchMembership(
  { client, id, onChange }: { client: Pick<Client, "call">; id: string; onChange: SyncEngine["onChange"] },
  tell: (answer: Partial<WhoIsIn>) => void,
  missed: (error: unknown) => void,
  shared?: () => void,
) {
  const newest = newestOnly();
  let later: ReturnType<typeof setTimeout> | undefined;
  let tries = 0;
  let stopped = false;
  let answer: Promise<Partial<WhoIsIn>> | undefined;
  const ask = async () => {
    if (stopped) return;
    const mine = newest();
    clearTimeout(later);
    try {
      answer = whose(client, id, shared);
      const got = await answer;
      if (!mine()) return;
      tries = 0;
      tell(got);
    } catch (error) {
      if (!mine()) return;
      missed(error);
      if (error instanceof ApiError && !error.offline && !error.rateLimited && error.status < 500) return;
      later = setTimeout(() => void ask(), retryDelay(tries++));
    }
  };
  const refresh = () => void ask();
  refresh();
  const unsubscribe = onChange((e) => {
    if (!e || (e.kind === "shared.changed" && e.ref === id) || (e.kind === "sharing.changed" && e.thread === id)) refresh();
  });
  return {
    ask: refresh,
    answer: () => answer?.catch(() => undefined),
    stop: () => {
      stopped = true;
      newest();
      clearTimeout(later);
      unsubscribe();
    },
  };
}

/** An answer in somebody else's artifact, without saying who gave it: "Approved", "Answered Retry once". */
export function answeredLine(reply: ReplyView, posts: PostView[] = []): string {
  return answerSummary(reply, posts, "");
}

/** What leaving asks and says. */
export const leaveWords = {
  action: "Leave",
  title: (title: string) => `Leave “${title || "Untitled"}”?`,
  /** Where a heading has no room for the title: it stands in the message. */
  ask: "Leave?",
  message: ({ owner, role }: Membership) =>
    `You'll lose access. ${nameOf(owner)} will see that you left.${role === "edit" ? " What you wrote stays." : ""}`,
  stay: "Stay",
  done: (title: string) => `You left “${title || "Untitled"}”`,
} as const;

/** Takes you out. There is no Undo: only a new invitation lets you in again. */
export async function leaveOriginal(client: Pick<Client, "call">, id: string, title = ""): Promise<string> {
  await client.call("shared-leave", { params: { id } });
  return leaveWords.done(title);
}

/** What you read where somebody else's artifact was, once it doesn't open any more. The server never says why. */
export function closedWords(owner: Owner): { title: string; message: string } {
  const who = nameOf(owner);
  return {
    title: "No longer available",
    message: `It was deleted, or ${who} stopped sharing it with you.`,
  };
}
