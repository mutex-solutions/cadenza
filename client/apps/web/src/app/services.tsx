import { createContext, useContext, useSyncExternalStore } from "react";
import { goneLine } from "./gone.ts";
import { noWayTo, offlineNow } from "./noWayTo.ts";
import { ownWork, RecentStore, type Source, type ImageConverter } from "@cadenza/app-state";
import { LibraryStore } from "@cadenza/app-state/web";
import {
  csrfFromCookies,
  deviceChange,
  readArtifact,
  indexedDBStorage,
  noting,
  type AskedReads,
  type SyncEngine,
  type Client,
  type KV,
  type SyncState,
} from "@cadenza/app-transport";
import { createClient } from "@cadenza/app-transport/startClient";
import type { Event as ChangeEvent, FileRef } from "@cadenza/app-transport/api";
import { Toaster } from "@cadenza/ui-web";
import { forgetMarks } from "./activeMarks.ts";
import { withEarly } from "./early.ts";
import { fileResolver } from "./files.ts";
import { apiUrl } from "./config.ts";
import { keptSaves, read, SIGNED_IN } from "./kept.ts";
import { homeSync, type HomeSync } from "./homeSync.ts";
import { keptLibrary } from "./keptLibrary.ts";
import { groupByPref } from "./prefs.ts";
import { browserRecent } from "./recent.ts";
import { quietly, untilLoaded } from "./staleChunks.ts";
import { Sources } from "../features/sources/sources.ts";
import { browserShelf } from "../features/sources/browser.ts";

/** How far an upload is, from 0 to 1, and a way to stop it. */
interface UploadHow {
  onPart?: (part: number) => void;
  signal?: AbortSignal;
}

/** Everything the screens need from the outside world; tests pass fakes. */
export interface Services {
  client: Client;
  sync: HomeSync;
  /** The library, shared by the full page and the sidebar. */
  library: LibraryStore;
  /** Messages at the bottom of the screen, with Undo. */
  toaster: Toaster;
  /** of: somebody else's artifact that holds the file. */
  resolveFile: (sha256: string, name?: string, of?: string) => Promise<string>;
  /** Converts picked files (photos to WebP) and stores them; returns refs to send. */
  upload: (files: File[], how?: UploadHow) => Promise<FileRef[]>;
  /** The same, to another server. */
  uploadTo: (client: Client, files: File[], how?: UploadHow) => Promise<FileRef[]>;
  /** Subscribe to every change from the server (e.g. machines page); none is given when some may have been missed. */
  onChange: (f: (e?: ChangeEvent) => void) => () => void;
  /** Set by the app shell: called when the server says we're not logged in. */
  unauthorized: { handler: () => void };
  /** The other servers shown next to this one. */
  sources: Sources;
  source?: Source;
  homeLibrary: LibraryStore;
  /** What this browser opened (Recently viewed); shared by every source's screens. */
  recent: RecentStore;
  /** On another source's screens: this server's own services (Save a copy goes there). */
  home?: Services;
}

export interface ServiceOptions {
  /** The API's address; defaults to /config.js's (the same origin when unset). */
  baseUrl?: string;
  fetch?: typeof fetch;
  storage?: KV;
  eventSource?: ((url: string) => EventSource) | null;
  converter?: ImageConverter;
  pollMs?: number;
  /** Delay before the library fetches after typing or a change. */
  libraryDebounceMs?: number;
  /** The page's own address; defaults to the browser's. */
  origin?: string;
}

/** Loaded once someone is signed in, so a picked file is sent at once. */
export const sendingFiles = () => import("./uploads.ts");

/** Sends picked files to a server; the code for it loads with the first ones. */
function uploader(o: ServiceOptions): Services["uploadTo"] {
  return async (to, files, how) => {
    if (!files.length) return [];
    const { sendFiles } = await untilLoaded(sendingFiles);
    return sendFiles(to, files, { ...how, converter: o.converter, fetch: o.fetch });
  };
}

function homeClient(o: ServiceOptions, unauthorized: Services["unauthorized"], reads: AskedReads, onMe: (after: number) => void): Client {
  const baseUrl = o.baseUrl ?? apiUrl();
  const client = createClient({
    baseUrl,
    fetch: withEarly(o.fetch ?? ((input, init) => globalThis.fetch(input, init)), onMe),
    onUnauthorized: () => unauthorized.handler(),
    csrf: () => csrfFromCookies(document.cookie),
    signIn: () => read(SIGNED_IN),
    showsDrawings: true,
    showsAuthors: baseUrl ? "asked" : "always",
    noWay: noWayTo(baseUrl),
    offline: offlineNow,
  });
  return noting(client, reads);
}

/** Who wants to hear of every change, and how to tell them. */
function changeListeners() {
  const all = new Set<(e?: ChangeEvent) => void>();
  const onChange: SyncEngine["onChange"] = (f) => {
    all.add(f);
    return () => all.delete(f);
  };
  const tell = (e?: ChangeEvent) => {
    for (const f of all) f(e);
  };
  return { onChange, tell };
}

export function createServices(o: ServiceOptions = {}): Services {
  const unauthorized = { handler: () => {} };
  const reads: AskedReads = { asked: [] };
  const direct = homeClient(o, unauthorized, reads, (after) => sync.followFrom(after));
  const { client, own } = ownWork(direct, (id) => library.changed(id), keptSaves);
  const { onChange, tell } = changeListeners();
  const storage = o.storage ?? indexedDBStorage("cadenza");
  const kept = keptLibrary(storage);
  const library = new LibraryStore({ client, kept, groupBy: groupByPref.get(), debounceMs: o.libraryDebounceMs });
  const arrived = (from: Client, e: ChangeEvent, id?: string) => {
    if (!["copy.shared", "shared.changed", "share.decided", "sharing.changed"].includes(e.kind)) return;
    void quietly(() => import("../features/sharing/arrived.ts")).then(
      (m) => m.arrived(from, e, { toaster, recent, sources, id, go: (url) => location.assign(url) }),
      () => undefined,
    );
  };
  const recent = browserRecent();
  const sync = homeSync(onChange, {
    libraryOnly: true,
    onGone: (id) => recent.gone("", id),
    client,
    reads,
    storage,
    onClear: () => {
      reads.asked = [];
      forgetMarks(client);
      toaster.clear();
      return kept.forget();
    },
    eventSource: o.eventSource,
    pollMs: o.pollMs,
    onEvent: (e) => {
      const read = readArtifact(e);
      if (read) return library.markSeen(read, e.at);
      if (!deviceChange(e.kind)) library.changed(own(e));
      const gone = goneLine(e.kind);
      if (gone) toaster.show(gone);
      arrived(client, e);
      tell(e);
    },
    onResync: () => {
      library.changed();
      tell();
    },
  });
  const toaster = new Toaster();
  const sources = new Sources({
    shelf: browserShelf("localStorage"),
    tab: browserShelf("sessionStorage"),
    homeApi: client.baseUrl,
    exclusive: (id, run) => (navigator.locks ? navigator.locks.request(`cadenza.source.${id}`, run) : run()),
    onSignInError: (message) => toaster.show(message),
    fetch: o.fetch ?? ((input, init) => globalThis.fetch(input, init)),
    assign: (url) => location.assign(url),
    origin: o.origin ?? location.origin,
    pollMs: o.pollMs,
    onEvent: arrived,
    recent,
    toaster,
  });
  library.subscribe((s) => sources.follow(s.filters, s.groupBy));
  const uploadTo = uploader(o);
  return {
    client,
    sync,
    library,
    toaster,
    upload: (files, how) => uploadTo(client, files, how),
    uploadTo,
    resolveFile: fileResolver(client),
    onChange,
    unauthorized,
    sources,
    homeLibrary: library,
    recent,
  };
}

const Ctx = createContext<Services | null>(null);
export const ServicesProvider = Ctx.Provider;

export function useOptionalServices() {
  return useContext(Ctx);
}
export function useServices(): Services {
  const s = useContext(Ctx);
  if (!s) throw new Error("no ServicesProvider");
  return s;
}

/** Subscribe to the value the screen uses, not every change to the inbox. */
export function useSync<T>(select: (state: SyncState) => T): T {
  const { sync } = useServices();
  return useSyncExternalStore(sync.subscribe, () => select(sync.getState()));
}
