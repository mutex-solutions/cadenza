// Share on a server that keeps what is published and set, for the tests of its sheet.
import { jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import type { Shell } from "../app/shell";
import { ShareSheet } from "../features/artifact/ShareSheet";
import { fakeClient, fakeShell, fakeSync, renderInApp } from "./artifact";

export const HOST: ShareHost = {
  id: "h1",
  name: "Work",
  url: "https://cz.work.test",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
};
export const PAGE: SentCopy = {
  id: "c1",
  artifact_id: "t1",
  title: "Offer",
  audience: "public",
  host_id: "h1",
  host: "Work",
  link: "https://cz.work.test/p/offer",
  version: 3,
  behind: 0,
  sync: "manual",
  state: "public",
  created_at: 5,
  updated_at: 5,
};
export const SENT: SentCopy = {
  ...PAGE,
  id: "c9",
  audience: "person",
  to: "@thu",
  link: undefined,
  host_id: undefined,
  host: undefined,
  state: "opened",
};

interface World {
  hosts?: ShareHost[];
  copies?: SentCopy[];
  can?: { set_pages: boolean; tell: boolean; match_email: boolean };
  features?: string[];
  mode?: string;
  over?: Record<string, (o: unknown) => unknown>;
  /** The version on screen, of 3. */
  version?: number;
}

/** Share on a server that keeps what is published and set. */
export async function openShare({
  hosts = [HOST],
  copies = [],
  can,
  features = ["several-links", "give"],
  mode = "local",
  over = {},
  version = 3,
}: World = {}) {
  const state: { hosts: ShareHost[]; copies: SentCopy[]; wait?: Promise<void> } = { hosts, copies };
  const id = (o: unknown) => (o as { params: { id: string } }).params.id;
  const body = (o: unknown) => (o as { body: Record<string, unknown> }).body;
  const change = (o: unknown, to: Partial<SentCopy>) => {
    state.copies = state.copies.map((c) => (c.id === id(o) ? { ...c, ...to } : c));
    return state.copies.find((c) => c.id === id(o));
  };
  const client = fakeClient({
    "share-hosts": () => ({ hosts: state.hosts }),
    // `wait` holds the next answers back.
    "artifact-copies": async () => {
      await state.wait;
      return { copies: state.copies };
    },
    version: () => ({ mode, features }),
    "share-host-can": () => can ?? { set_pages: true, tell: true, match_email: true },
    // Your @name on the page's source is live already; a test about the line says otherwise.
    "share-host-handle": () => ({ handle: "long", server: "work.test" }),
    people: () => ({ sent_to: [{ id: "p1", handle: "mai", name: "Mai", server: "" }], contacts: [], blocked: [] }),
    "copy-publish": (o) => {
      const { name, ends_at, sync, host_id } = body(o) as { name?: string; ends_at?: number; sync: boolean; host_id?: string };
      const page = {
        ...PAGE,
        id: `n${state.copies.length}`,
        created_at: 100,
        name,
        ends_at,
        sync: sync ? "auto" : "manual",
        host_id,
        link: "https://cz.work.test/p/new",
      };
      state.copies = [page, ...state.copies];
      return page;
    },
    "copy-set": (o) => {
      const { on, ...rest } = body(o) as { on?: boolean };
      return change(o, { ...rest, ...(on === undefined ? {} : { off: !on }) });
    },
    "copy-sync": (o) => change(o, { sync: body(o).sync ? "auto" : "manual" }),
    "copy-renew": (o) => change(o, { link: "https://cz.work.test/p/other" }),
    "copy-remove": (o) => change(o, { state: "removed" }),
    "copy-update": (o) => change(o, { version: 4, behind: 0 }),
    "copy-send": () => ({}),
    "publish-tell": (o) => ({ to: body(o).to, state: "sent" }),
    ...over,
  });
  const shell = fakeShell();
  const list = [{ id: "src1", name: "Home", url: "https://cadenza.test", addedAt: 0 }];
  const home = { ...shell, sources: { ...shell.sources, list } as Shell["sources"] };
  const onClose = jest.fn();
  const sync = fakeSync();
  const sheet = <ShareSheet id="t1" title="Offer for Lan" version={version} latest={3} onClose={onClose} />;
  await renderInApp(sheet, { client, shell: home, sync });
  // Without the new Share it is the sheet of an older server.
  if (features.includes("several-links")) await screen.findByRole("tab", { name: "Publish" });
  else await screen.findByTestId("share-send");
  const calls = (name: string) => client.call.mock.calls.filter(([n]) => n === name).map(([, o]) => o);
  /** The server says that this artifact's copies changed. */
  const changed = () => act(async () => sync.onChange.mock.calls[0]?.[0]({ seq: 1, at: 1, kind: "copy.changed", thread: "t1" }));
  return { client, shell: home, calls, onClose, state, changed };
}
export const tab = (name: string) => fireEvent.press(screen.getByRole("tab", { name }));
export const press = (testID: string) => fireEvent.press(screen.getByTestId(testID));

/** An answer that comes when the test says so. */
export function held<T>() {
  let resolve: (value: T) => void = () => undefined;
  const promise = new Promise<T>((done) => (resolve = done));
  return { promise, resolve };
}
