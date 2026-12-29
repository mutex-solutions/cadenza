// Share on a server that keeps what is published and set, for the tests of its sheet.
import { jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import type { ArtifactSharing, FirstShare, SentCopy, ShareHost, ShareLink } from "@cadenza/app-transport/api";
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

/** Mai was invited by name, Hoa came by the link "Customer". */
export const LINK: ShareLink = {
  id: "sl1",
  artifact_id: "t1",
  name: "Customer",
  role: "view",
  state: "open",
  ends_at: Date.now() + 6 * 86_400_000,
  created_at: Date.now() - 86_400_000,
};
export const SHARING: ArtifactSharing = {
  role: "owner",
  owner: { id: "me", handle: "long", name: "Long", server: "" },
  people: [
    {
      person: { id: "p1", handle: "mai", name: "Mai", server: "" },
      role: "edit",
      state: "in",
      came_by: "handle",
      at: Date.now() - 3 * 86_400_000,
    },
    {
      person: { id: "p2", handle: "hoa", name: "Hoa", server: "" },
      role: "view",
      state: "in",
      came_by: "link",
      link_id: "sl1",
      at: Date.now() - 60_000,
    },
    { to: "thu@example.com", role: "view", state: "invited", came_by: "email", link_id: "sl9", at: Date.now() - 60_000 },
  ],
  copies: [],
  links: [LINK],
};
const FIRST: FirstShare = { versions: 3, files: 0, comments: 2, pages: 0, check: { state: "clean" } };

interface World {
  /** Who can see the artifact itself; the server names "share" with it. */
  sharing?: Partial<ArtifactSharing>;
  first?: FirstShare;

  hosts?: ShareHost[];
  copies?: SentCopy[];
  can?: { set_pages: boolean; tell: boolean; match_email: boolean };
  features?: string[];
  mode?: string;
  over?: Record<string, (o: unknown) => unknown>;
  /** The version on screen, of 3. */
  version?: number;
  onAgents?: () => void;
  /** How the test waits for the sheet, when it is not until its tabs are there. */
  opened?: () => Promise<unknown>;
}

interface State {
  hosts: ShareHost[];
  copies: SentCopy[];
  sharing: ArtifactSharing;
  wait?: Promise<void>;
}
const id = (o: unknown) => (o as { params: { id: string } }).params.id;
const body = (o: unknown) => (o as { body: Record<string, unknown> }).body;

/** Who can see the artifact itself, and its links. */
function sharingRoutes(state: State, first: FirstShare): Record<string, (o: unknown) => unknown> {
  const changeLink = (o: unknown, to: Partial<ShareLink>) => {
    const links = state.sharing.links.map((l) => (l.id === id(o) ? { ...l, ...to } : l));
    state.sharing = { ...state.sharing, links };
    return { ...links.find((l) => l.id === id(o)), address: `https://cadenza.test/l/${to.name ?? id(o)}-now` };
  };
  return {
    // Every answer is a new object, as one read from a server is.
    sharing: () => structuredClone({ ...state.sharing, copies: state.copies }),
    "first-share": () => first,
    "share-give": (o) => {
      const { to, role } = body(o) as { to: string; role: string };
      const person = { id: `p_${to}`, handle: to.replace("@", ""), name: "", server: "" };
      const given = { person, role, state: "invited", came_by: "handle", at: Date.now() };
      state.sharing = { ...state.sharing, people: [...state.sharing.people, given] };
      return { with: given };
    },
    "share-link-create": (o) => {
      const { send_id: _, as: __, ...chosen } = body(o) as unknown as ShareLink & { send_id: string; as?: string };
      const link = { ...chosen, id: `sl${state.sharing.links.length + 5}`, artifact_id: "t1", state: "open", created_at: Date.now() };
      state.sharing = { ...state.sharing, links: [link, ...state.sharing.links] };
      return { ...link, address: "https://cadenza.test/l/made" };
    },
    "share-link-address": (o) => changeLink(o, {}),
    "share-link-set": (o) => {
      const { on, ...rest } = body(o) as { on?: boolean };
      return changeLink(o, { ...rest, ...(on === undefined ? {} : { state: on ? "open" : "off" }) });
    },
    "share-link-renew": (o) => ({ ...changeLink(o, { state: "open", used_by: undefined }), address: "https://cadenza.test/l/new" }),
    "share-link-delete": (o) => {
      state.sharing = { ...state.sharing, links: state.sharing.links.filter((l) => l.id !== id(o)) };
    },
    "share-person-set": (o) => {
      const { person } = (o as { params: { person: string } }).params;
      const { role, removed, renew_link } = body(o) as { role?: string; removed?: boolean; renew_link?: boolean };
      const mine = (p: ArtifactSharing["people"][number]) => (p.person?.id ?? p.link_id) === person;
      const people = state.sharing.people.flatMap((p) => (!mine(p) ? [p] : removed ? [] : [{ ...p, role: role ?? p.role }]));
      state.sharing = { ...state.sharing, people };
      return renew_link ? { link: { ...LINK, address: "https://cadenza.test/l/renewed" } } : { with: people.find(mine) };
    },
  };
}

function homeShell() {
  const shell = fakeShell();
  const list = [{ id: "src1", name: "Home", url: "https://cadenza.test", addedAt: 0 }];
  return { ...shell, sources: { ...shell.sources, list } as Shell["sources"] };
}

/** Until the sheet is there: without the new Share it is the sheet of an older server. */
const sheetThere = (features: string[]) =>
  features.includes("several-links") ? screen.findByRole("tab", { name: "Publish" }) : screen.findByTestId("share-send");

/** Share on a server that keeps what is published and set. */
export async function openShare({
  hosts = [HOST],
  copies = [],
  can,
  sharing,
  first = FIRST,
  features = ["several-links", "give", ...(sharing ? ["share"] : [])],
  mode = "local",
  over = {},
  version = 3,
  onAgents,
  opened,
}: World = {}) {
  const state: State = {
    hosts,
    copies,
    sharing: { ...SHARING, people: [], links: [], ...sharing },
  };
  const change = (o: unknown, to: Partial<SentCopy>) => {
    state.copies = state.copies.map((c) => (c.id === id(o) ? { ...c, ...to } : c));
    return state.copies.find((c) => c.id === id(o));
  };
  const client = fakeClient({
    ...sharingRoutes(state, first),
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
  const home = homeShell();
  const onClose = jest.fn();
  const sync = fakeSync();
  const sheet = (
    <ShareSheet id="t1" title="Offer for Lan" kind="canvas" version={version} latest={3} onAgents={onAgents} onClose={onClose} />
  );
  await renderInApp(sheet, { client, shell: home, sync });
  await (opened ?? (() => sheetThere(features)))();
  const calls = (name: string) => client.call.mock.calls.filter(([n]) => n === name).map(([, o]) => o);
  /** The server says that this artifact's copies changed. */
  const changed = () => act(async () => sync.onChange.mock.calls[0]?.[0]({ seq: 1, at: 1, kind: "copy.changed", thread: "t1" }));
  /** The server says that who can see it changed. */
  const sharingChanged = () => {
    for (const [tell] of sync.onChange.mock.calls) tell({ seq: 1, at: 1, kind: "sharing.changed", thread: "t1" });
  };
  return { client, shell: home, calls, onClose, state, changed, sharingChanged };
}
export const tab = (name: string) => fireEvent.press(screen.getByRole("tab", { name }));
export const press = (testID: string) => fireEvent.press(screen.getByTestId(testID));

/** An answer that comes when the test says so. */
export function held<T>() {
  let resolve: (value: T) => void = () => undefined;
  const promise = new Promise<T>((done) => (resolve = done));
  return { promise, resolve };
}
