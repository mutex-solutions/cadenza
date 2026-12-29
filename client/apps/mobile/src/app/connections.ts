import { fileFrom, fileLink, ownFileAddress, ownWork, readVersion, type RecentStore, type Source } from "@cadenza/app-state";
import { ApiError, createClient, endpointOf, neverLeft, SyncEngine, type Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { sawFileLink } from "../lib/fileOrigins";
import { FileUrlCache } from "../lib/fileUrls";
import { diskKV, keptSaves, type Disk } from "../lib/kept/disk";
import { KeptDrafts } from "../lib/kept/drafts";
import { KeptFiles } from "../lib/kept/files";
import { pictureAt } from "../lib/kept/picture";
import { sizeAt } from "../lib/kept/size";
import { KeptThumbs } from "../lib/kept/thumbs";
import { KeptViewer } from "../lib/kept/viewer";
import { sourceAuth } from "../lib/sourceAuth";
import type { SourceToken } from "../lib/sourceStore";

/** How often a source is checked for changes while the app is on screen; push covers the rest. */
const POLL_MS = 5000;

/** Everything the screens use to talk to one source. */
export interface SourceConn {
  source: Source;
  signedIn: boolean;
  client: Client;
  /** Thread data and the change feed (polling: React Native has no EventSource). */
  sync: SyncEngine;
  /** File links; the files of an artifact opened before are kept for when the source can't be reached. */
  files: KeptFiles;
  /** The viewer's script and its parts as the source last served them. */
  viewer: KeptViewer;
  /** The library rows' thumbnails, kept for when the source can't be reached. */
  thumbs: KeptThumbs;
  /** The drafts of new canvases, kept for when the source can't be reached. */
  drafts: KeptDrafts;
  /** The server's id for this phone when it was approved in Local mode, if known. */
  trustedDeviceId?: string;
}

export interface ConnectDeps {
  recent?: RecentStore;
  token: (id: string) => SourceToken | null;
  /** Another value once somebody else has the source: the connections of the person before send nothing more. */
  person?: (id: string) => number;
  saveToken: (id: string, t: SourceToken) => Promise<void>;
  /** The source's address by now; connections made before it moved send there too. */
  address?: (id: string) => string | undefined;
  /** Told with every answer whether the server sends the app to another address. */
  heard?: (source: Source, away: boolean) => void;
  /** A 401: the source shows as signed out. */
  onSignedOut: (id: string) => void;
  /** An artifact was written on this phone, and the source has it: its row joins the library at once. */
  onOwn: (id: string, artifactId: string) => void;
  /** A change on the source, with the event and its kind: the library reloads it. own: the artifact, when it was written here. */
  onChange: (id: string, kind: string, e: ChangeEvent, own?: string) => void;
  /** The source was away, or too far behind, and changes were missed: the library reloads it. */
  onResync: (id: string) => void;
  /** Where what a source showed is kept, to read it when the source can't be reached. */
  disk: (id: string) => Disk;
}

/**
 * A client that sends no change to a source known to be away before the source answers a question: without an answer
 * nothing was sent, and the error says so, not that the change may have gone through. Signing out is always tried.
 * question: asks through the client the screens have. confirmed: the source took a change or gave its library, so it can
 * be reached.
 */
function askingFirst(client: Client, offline: () => boolean, question: () => Promise<unknown>, confirmed: () => void): Client {
  const call: Client["call"] = async (name, ...args) => {
    const { method, auth } = endpointOf(name);
    if (name === "library") {
      const page = await client.call(name, ...args);
      confirmed();
      return page;
    }
    if (method === "GET" || auth === "none" || name === "logout") return client.call(name, ...args);
    if (offline()) {
      await question().catch((e: unknown) => {
        if (e instanceof ApiError && e.offline) throw neverLeft(name);
      });
    }
    const out = await client.call(name, ...args);
    confirmed();
    return out;
  };
  return { ...client, call };
}

/** connect builds one source's client, change feed and file links. */
export function connect(source: Source, d: ConnectDeps): SourceConn {
  // The hosted service answers on its API host, not the web address the source is known by.
  const api = source.url;
  const person = d.person?.(source.id);
  const auth = sourceAuth({
    origin: api,
    at: () => d.address?.(source.id) ?? api,
    heard: (away) => d.heard?.(source, away),
    mine: () => d.person?.(source.id) === person,
    get: () => d.token(source.id),
    save: (t) => d.saveToken(source.id, t),
    fetch: (input, init) => globalThis.fetch(input, init),
    now: Date.now,
  });
  const direct = createClient({
    baseUrl: api,
    token: auth.token,
    session: auth.session,
    beforeRead: () => wait(),
    showsAuthors: "always",
    showsDrawings: true,
    onUnauthorized: () => d.onSignedOut(source.id),
  });
  const offline = () => sync.getState().connection === "offline";
  const disk = d.disk(source.id);
  const { client, own } = ownWork(
    askingFirst(
      direct,
      offline,
      () => readVersion(client),
      () => sync.answered(),
    ),
    (id) => d.onOwn(source.id, id),
    keptSaves(disk),
  );
  const sync = new SyncEngine({
    client,
    storage: diskKV(disk),
    onGone: (id, previous) => {
      files.forget(id, previous?.posts.flatMap((p) => p.attachments) ?? []);
      d.recent?.gone(source.id, id);
    },
    eventSource: null,
    pollMs: POLL_MS,
    onEvent: (e) => d.onChange(source.id, e.kind, e, own(e)),
    onResync: () => d.onResync(source.id),
  });
  const wait = sync.firstReads.hold();
  // Every file on this phone comes by one of these two: shown, previewed, measured or kept.
  const takes = async (url: string) => !!(await fileFrom(client, url));
  const urls = new FileUrlCache(async (sha256, name, of) => {
    const link = await fileLink(client, sha256, name, of);
    const url = await ownFileAddress(client, link.url);
    sawFileLink(api, url);
    return { ...link, url };
  });
  const files = new KeptFiles({
    url: (sha256, name, of) => urls.get(sha256, name, of),
    size: (url) => sizeAt(url, takes),
    disk,
    offline,
  });
  const thumbs = new KeptThumbs({ disk, offline, read: (url, max) => pictureAt(url, takes, max), saw: (url) => sawFileLink(api, url) });
  const viewer = new KeptViewer({ disk, url: `${api}/viewer/viewer.js` });
  const drafts = new KeptDrafts({ client, disk });
  const token = d.token(source.id);
  const trustedDeviceId = token?.kind === "password" ? token.deviceId : undefined;
  return { source, signedIn: token !== null, client, sync, files, viewer, thumbs, drafts, trustedDeviceId };
}
