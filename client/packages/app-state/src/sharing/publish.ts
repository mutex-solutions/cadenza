/** Publishing one more page: where it can live, what is chosen for it, and one page for each press however often it is asked. */
import { ApiError, type Client, serverNow } from "@cadenza/app-transport";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { newId } from "../artifact/newId.ts";
import { isHere, newCopySync, shareRows, type ShareRow, type ShareSource } from "./destinations.ts";
import { endLine } from "./publicPages.ts";

/** Days until a page ends; 0 is never. */
export type PageDays = 0 | 1 | 7 | 30;

export const PAGE_ENDS: readonly { days: PageDays; label: string }[] = [
  { days: 1, label: "1 day" },
  { days: 7, label: "7 days" },
  { days: 30, label: "30 days" },
  { days: 0, label: "Never" },
];

const DAY = 86_400_000;

/** The moment a page ends, by the server's time: 0 is never. */
export const endsAfter = (days: PageDays, now: number = serverNow()): number => (days ? now + days * DAY : 0);

/** The end as it is sent: in days, which the server counts. A server from before 0.3.23 knows only the moment. */
export const endsIn = (days: PageDays) => ({ ends_at: endsAfter(days), ends_in_days: days });

export interface PageChoices {
  /** "" is this source itself, not set up as a place yet. */
  hostId: string;
  /** Only its owner sees it. */
  name: string;
  days: PageDays;
  /** Keep up to date. */
  sync: boolean;
}

export interface PublishPlace {
  hostId: string;
  name: string;
  address: string;
  /** This server itself: its people are the ones known here. */
  here?: boolean;
}

/** Which place it is while a sheet is open: this server gets its id as a place only with its first page. */
export const placeKey = (p: PublishPlace): string => (p.here ? "here" : p.hostId);

/** Every place a new page can live, also one that has pages already, and the servers that could be connected. */
export function publishPlaces(
  here: ShareSource,
  hosts: readonly ShareHost[],
): { places: PublishPlace[]; connect: (ShareRow & { kind: "connect" })[] } {
  const rows = shareRows(here, hosts, []);
  return {
    places: rows.flatMap((r) =>
      r.kind === "create" ? [{ hostId: r.hostId, name: r.name, address: r.address, here: isHere(r.hostId, here, hosts) }] : [],
    ),
    connect: rows.filter((r) => r.kind === "connect"),
  };
}

/** The servers a home server could be connected to so that copies reach people, for the line that says nobody else is here. */
export const aloneRows = (here: ShareSource, hosts: readonly ShareHost[]): (ShareRow & { kind: "connect" })[] =>
  publishPlaces(here, hosts).connect.map((r) => ({
    ...r,
    lead: undefined,
    line: r.hosted
      ? "People there can get your copies. Your library stays here."
      : "A Public source, like your company's. You confirm a code on it.",
  }));

/** What holds for a page in smaller words: its name, where it is if there are several places, and Keep up to date. */
export const holdsLine = (p: { name?: string; place?: string; sync: boolean }): string =>
  [p.name && `“${p.name}”`, p.place && `on ${p.place}`, p.sync ? "Updates with new versions" : "Doesn't update"]
    .filter(Boolean)
    .join(" · ");

/** The choices in force, said in one line and a smaller one. The place is named only where there are several. */
export function choicesLine(
  c: PageChoices,
  place: { name: string } | undefined,
  now: number = serverNow(),
): { line: string; more: string } {
  return { line: endLine(endsAfter(c.days, now), now), more: holdsLine({ ...c, place: place?.name }) };
}

/** The pages being made now, by what was asked for: Share closed and opened again meanwhile finds its press here. */
const making = new WeakMap<Pick<Client, "call">, Map<string, Promise<SentCopy>>>();

/** Makes pages. A press that got no answer and the next one with the same choices ask for the same page. */
export class Publisher {
  private press: { what: string; id: string } | undefined;

  constructor(private readonly client: Pick<Client, "call">) {}

  /** latest: the newest version there is. An older one is never kept up to date. */
  publish(artifactId: string, c: PageChoices, version?: number, latest?: number): Promise<SentCopy> {
    const what = JSON.stringify([artifactId, c.hostId, c.name.trim(), c.days, c.sync, version]);
    const mine = making.get(this.client) ?? new Map<string, Promise<SentCopy>>();
    making.set(this.client, mine);
    const running = mine.get(what);
    if (running) return running;
    const made = this.make(what, artifactId, c, version, latest).finally(() => mine.delete(what));
    mine.set(what, made);
    return made;
  }

  private async make(what: string, artifactId: string, c: PageChoices, version?: number, latest?: number): Promise<SentCopy> {
    if (this.press?.what !== what) this.press = { what, id: newId() };
    const { id } = this.press;
    try {
      const hostId = c.hostId || (await this.client.call("share-host-here")).id;
      const made = await this.client.call("copy-publish", {
        params: { id: artifactId },
        body: {
          host_id: hostId,
          sync: newCopySync(c.sync, version, latest),
          version,
          name: c.name.trim() || undefined,
          ...(c.days && endsIn(c.days)),
          send_id: id,
        },
      });
      this.press = undefined;
      return made;
    } catch (e) {
      // Published and then removed: the next press is a page of its own.
      if (e instanceof ApiError && e.kind === "not_found") this.press = undefined;
      throw e;
    }
  }
}
