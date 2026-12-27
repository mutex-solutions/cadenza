/** Unpublish and Publish again on an artifact of your own: the calls, what is said after them, and their Undo. */
import type { Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent, PublishAgainOutput, UnpublishOutput } from "@cadenza/app-transport/api";

/** Under Unpublish and Publish again in the menus. */
export const publishedHint = (unpublished?: boolean): string =>
  unpublished
    ? "Agents can read it again. Public pages and share links stay off"
    : "Hides it from agents and turns off public pages and share links";

/** On an unpublished artifact, beside Publish again. It promises only what is sure: a public page on a server that was away may still be open. */
export const unpublishedLine = "Hidden from agents. Check public pages and links under Share.";

const count = (n: number | undefined, one: string, many: string) => (n ? [`${n} ${n === 1 ? one : many}`] : []);

/** Whether an event says that the artifact was unpublished or published again. */
export const publishedOrNot = (e: Pick<ChangeEvent, "kind" | "thread">, id: string): boolean =>
  e.thread === id && (e.kind === "artifact.unpublished" || e.kind === "artifact.published");

/** @internal What Unpublish did. A server before v0.3.14 answers nothing and leaves public pages open. */
export function unpublishedText(out: Partial<UnpublishOutput> | undefined): string {
  if (!out?.closed)
    return "Hidden from agents. This server is older: public pages stay open and share links still work. Check both under Share.";
  const [page, ...more] = out.closed;
  const where = page?.host ? ` on ${page.host}` : "";
  const off = more.length ? ` Its ${more.length + 1} public pages are off.` : page ? ` Its public page${where} is off.` : "";
  const links = out.closed_links?.length ?? 0;
  const switched = links ? ` ${links} share ${links === 1 ? "link is" : "links are"} off.` : "";
  const still = [
    ...count(out.people, "person still has it", "people still have it"),
    ...count(out.copies, "sent copy stays", "sent copies stay"),
    ...count(out.links, "share link still works", "share links still work"),
  ];
  return [`Unpublished.${off}${switched}`, ...still.map((s) => `${s}.`)].join(" ");
}

/** @internal */
export function publishedAgainText(out: Partial<PublishAgainOutput> | undefined): string {
  const n = out?.pages_off ?? 0;
  const links = out?.links_off ?? 0;
  if (links) {
    const what = [...count(n, "public page", "public pages"), ...count(links, "share link", "share links")].join(" and ");
    const one = links + n === 1;
    return `Agents can read it again. ${what} ${one ? "is" : "are"} still off. Turn ${one ? "it" : "them"} on under Share.`;
  }
  if (!n) return "Published again";
  return `Agents can read it again. ${n === 1 ? "Its public page is" : `${n} public pages are`} still off: turn ${n === 1 ? "it" : "them"} on under Share → Publish.`;
}

/** Long enough to read more than a word. */
const READ_MS = 12_000;

export interface PublishedSaid {
  text: string;
  ms?: number;
  /** Puts back just what this changed. */
  undo: () => Promise<void>;
}

/** Publishes an artifact again, or takes it back. */
export async function setPublished(client: Pick<Client, "call">, id: string, on: boolean): Promise<PublishedSaid> {
  const params = { id };
  const said = (text: string, undo: () => Promise<unknown>): PublishedSaid => ({
    text,
    ms: text.length > 20 ? READ_MS : undefined,
    undo: async () => void (await undo()),
  });
  if (on) {
    const out = await client.call("artifact-publish", { params, body: {} });
    return said(publishedAgainText(out), () => client.call("artifact-unpublish", { params, body: { keep_pages: true } }));
  }
  const out = await client.call("artifact-unpublish", { params, body: {} });
  const open = [...(out?.closed?.map((p) => p.id) ?? []), ...(out?.closed_links ?? [])];
  return said(unpublishedText(out), () => client.call("artifact-publish", { params, body: { open } }));
}
