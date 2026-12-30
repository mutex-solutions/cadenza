import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { FlatList, StyleSheet } from "react-native";
import { EMPTY_FILTER, readVersion, type Grouping, type Source, type SourcesLibraryState } from "@cadenza/app-state";
import { EMPTY_VIEW } from "@cadenza/app-state/test/library";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { secureStore } from "../../native/secureStore";
import { fakeLibrary, libItem, shellWith, sourceLib, yourItem } from "../../test/library";
import { textAt } from "../../test/textSize";
import { fakeClient } from "../../test/source";
import { LibraryScreen, type LibraryScreenProps } from "./LibraryScreen";
import { screenReaderProblems } from "../../test/a11y";

jest.mock("../../native/secureStore", () => {
  const data: Record<string, string> = {};
  return {
    secureStore: {
      getItemAsync: jest.fn(async (k: string) => data[k] ?? null),
      setItemAsync: jest.fn(async (k: string, v: string) => {
        data[k] = v;
      }),
      deleteItemAsync: jest.fn(async (k: string) => {
        delete data[k];
      }),
    },
  };
});

beforeEach(async () => {
  await secureStore.deleteItemAsync("cadenza.library.groupBy");
  jest.mocked(secureStore.setItemAsync).mockClear();
});

const HOME: Source = { id: "home", name: "Home", url: "https://home.example", addedAt: 0 };
const items = [libItem("a1", { title: "Checkout", open_questions: 1 }), yourItem("y1", { title: "Sketch" })];
const counts = { total: 9, matching: 2, needs_you: 1, starred: 0, clients: [], agents: [], authors: [] };

async function setup(
  state: Partial<SourcesLibraryState> = { libs: [sourceLib("home", items, { counts })] },
  extra: Partial<LibraryScreenProps> = {},
  list?: Source[],
  by?: Grouping,
) {
  const library = Object.assign(fakeLibrary(state), { grouping: by });
  const { Wrapper, toast } = shellWith(library, list);
  const props = {
    onOpen: jest.fn(),
    onOpenLink: jest.fn(),
    onSignIn: jest.fn(),
    menu: { copyLink: jest.fn(), access: jest.fn() },
    ...extra,
  };
  await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
  return { library, props, toast };
}

describe("LibraryScreen", () => {
  it("lays the notice about agents' public links over the list, which can be scrolled clear of it", async () => {
    const hosts = [{ id: "h1", name: "Mutex", url: "https://mutex.test", agents_may_publish: true }];
    const { client } = fakeClient({
      version: { features: ["agent-publishing"] },
      "agent-publishing": { on: true, notice: true, hosts },
      "agent-publishing-seen": undefined,
      shared: { items: [] },
      drafts: { drafts: [] },
    });
    const library = fakeLibrary({ libs: [sourceLib("home", items, { counts })] });
    const { Wrapper } = shellWith(library, undefined, { home: { signedIn: true, client } });
    const menu = { copyLink: jest.fn(), access: jest.fn() };
    await render(<LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
    const notice = await screen.findByTestId("agent-publish-notice");
    expect(within(screen.getByTestId("library")).queryByTestId("agent-publish-notice")).toBeNull();
    expect(notice).toHaveStyle({ position: "absolute" });
    await fireEvent(notice, "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 300, height: 260 } } });
    const room = () => (StyleSheet.flatten(screen.getByTestId("library-end").props.style) as { paddingBottom: number }).paddingBottom;
    expect(room()).toBeGreaterThanOrEqual(260);
    await fireEvent.press(screen.getByTestId("agent-publish-ok"));
    await waitFor(() => expect(screen.queryByTestId("agent-publish-notice")).toBeNull());
    expect(room()).toBe(0);
  });

  it("shows the title with the server's totals, headings and rows", async () => {
    await setup(undefined, {}, undefined, "client");
    expect(screen.getByRole("header", { name: "Library, 9, 1 needs you" })).toBeTruthy();
    expect(screen.getByRole("header", { name: "Yours, notes and uploads you added" })).toBeTruthy();
    expect(screen.getByRole("header", { name: "vm0, online · 1 session" })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Checkout, .*Claude Code asks a question/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Needs you, 1" })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("says it is loading until a source gives its library, never a count of 0", async () => {
    const list = [{ id: "home", name: "Home", url: "http://cz.local", addedAt: 0 }];
    const { library } = await setup({ libs: [], loading: true, filter: { ...EMPTY_FILTER, q: "check" } }, {}, list);
    expect(screen.getByText("Loading your library…")).toBeTruthy();
    expect(screen.getByRole("header", { name: "Library" })).toBeTruthy();
    expect(screen.queryByText("0")).toBeNull();
    expect(screen.queryByText(/0 of 0/)).toBeNull();
    const libs = [sourceLib("home", items, { counts })];
    await act(() => library.emit({ libs, allLibs: libs }));
    expect(screen.queryByText("Loading your library…")).toBeNull();
    expect(screen.getByRole("header", { name: "Library, 9, 1 needs you" })).toBeTruthy();
  });
  it("shows no count of 0 while signed out of one source and the other is still loading", async () => {
    const source = (id: string) => ({ id, name: id, url: `http://${id}.local`, addedAt: 0 });
    const out = sourceLib("home", [], { signedIn: false });
    const { library } = await setup({ libs: [out], loading: true }, {}, [source("home"), source("work")]);
    expect(screen.getByRole("header", { name: "Library" })).toBeTruthy();
    const libs = [out, sourceLib("work", items, { counts })];
    await act(() => library.emit({ libs, allLibs: libs, loading: false }));
    expect(screen.getByRole("header", { name: "Library, 9, 1 needs you" })).toBeTruthy();
  });
  it("heads your uploads with the phone or browser they came from", async () => {
    const upload = yourItem("u1", {
      title: "Receipt",
      client_id: "d_1",
      client_name: "Pixel 9",
      groups: { client: "c:Pixel 9", author: "yours" },
    });
    await setup({ libs: [sourceLib("home", [...items, upload], { counts })] }, {}, undefined, "client");
    expect(screen.getByRole("header", { name: "Pixel 9, what you added there" })).toBeTruthy();
    expect(screen.getByRole("header", { name: "Yours, notes and uploads you added" })).toBeTruthy();
    expect(screen.getByTestId("row-u1")).toBeTruthy();
  });
  it("opens a row in its source", async () => {
    const { props } = await setup();
    await fireEvent.press(screen.getByTestId("row-a1"));
    expect(props.onOpen).toHaveBeenCalledWith("home", "a1", undefined);
  });
  it("opens the version a search found its words in", async () => {
    const found = [libItem("a1", { title: "Checkout", found: { in: "text", post: "p_1" } })];
    const { props } = await setup({ libs: [sourceLib("home", found, { counts })] });
    await fireEvent.press(screen.getByTestId("row-a1"));
    expect(props.onOpen).toHaveBeenCalledWith("home", "a1", "p_1");
  });
  it("highlights the open artifact", async () => {
    await setup(undefined, { selected: { source: "home", id: "y1" } });
    expect(screen.getByTestId("row-y1").props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByTestId("row-a1").props.accessibilityState).toEqual({ selected: false });
  });
  it("refreshes on pull", async () => {
    const { library } = await setup();
    await act(() => screen.getByTestId("library").props.refreshControl.props.onRefresh());
    expect(library.refresh).toHaveBeenCalledTimes(1);
  });
  it("shows a draft made on another device after a pull", async () => {
    let drafts: object[] = [];
    const { client } = fakeClient({ drafts: () => ({ drafts }), shared: { items: [] } });
    const { Wrapper } = shellWith(fakeLibrary({ libs: [sourceLib("home", items)] }), undefined, { home: { signedIn: true, client } });
    const menu = { copyLink: jest.fn(), access: jest.fn() };
    await render(<LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
    drafts = [{ id: "d1", title: "From the browser", updated_at: 1 }];
    expect(screen.queryByText("From the browser")).toBeNull();
    await act(() => screen.getByTestId("library").props.refreshControl.props.onRefresh());
    expect(await screen.findByText("From the browser")).toBeTruthy();
  });
  it("shows no drafts under a filter, and those that match a search", async () => {
    const drafts = [{ id: "d1", title: "Checkout notes", updated_at: 1 }];
    const { client } = fakeClient({ drafts: { drafts }, shared: { items: [] } });
    const library = fakeLibrary({ libs: [sourceLib("home", items)] });
    const { Wrapper } = shellWith(library, undefined, { home: { signedIn: true, client } });
    const menu = { copyLink: jest.fn(), access: jest.fn() };
    await render(<LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
    expect(await screen.findByText("Checkout notes")).toBeTruthy();
    await act(async () => library.emit({ filter: { ...EMPTY_FILTER, q: "notes" } }));
    expect(await screen.findByText("Checkout notes")).toBeTruthy();
    await act(async () => library.emit({ filter: { ...EMPTY_FILTER, also: ["archived"] } }));
    expect(screen.queryByText("Checkout notes")).toBeNull();
  });
  it("loads more from every source at the end", async () => {
    const { library } = await setup({ libs: [sourceLib("home", items), sourceLib("work", [])] });
    await fireEvent(screen.getByTestId("library"), "endReached");
    expect(library.loadMore).toHaveBeenCalledWith("home");
    expect(library.loadMore).toHaveBeenCalledWith("work");
  });
  it("says the library is empty", async () => {
    await setup({ libs: [sourceLib("home", [])] });
    expect(screen.getByText("Nothing here yet.")).toBeTruthy();
    expect(screen.getByText("Agents add artifacts with cadenza post.")).toBeTruthy();
  });
  it("with no source yet (Not now), says so and offers Connect a server", async () => {
    await setup({ libs: [] });
    expect(screen.getByRole("header", { name: "No server yet" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Connect a server" })).toBeTruthy();
    expect(screen.queryByText(/Nothing here yet/)).toBeNull();
  });
  it("with a source configured but none loaded (an error, or one just removed), never says No server yet", async () => {
    await setup({ libs: [] }, {}, [{ id: "home", name: "Home", url: "http://cz.local", addedAt: 0 }]);
    expect(screen.queryByText("No server yet")).toBeNull();
    expect(screen.getByText(/Nothing here yet/)).toBeTruthy();
  });
  it("says what the filter found nothing for", async () => {
    await setup({ libs: [sourceLib("home", [])], filter: { ...EMPTY_FILTER, star: true } });
    expect(screen.getByText("Nothing found.")).toBeTruthy();
  });
  it("keeps the heading of a server too old for the filter and says why it shows nothing", async () => {
    const all = { ...counts, total: 9, matching: 1 };
    const old = sourceLib("work", [], { older: true, counts: { ...counts, matching: 0, needs_you: 0 } });
    await setup({ libs: [sourceLib("home", [items[0]!], { counts: all }), old], filter: { ...EMPTY_FILTER, agent: "codex" } });
    expect(screen.getByRole("header", { name: /^work/ })).toBeTruthy();
    expect(screen.getByText("This filter needs a newer server.")).toBeTruthy();
    // Its library isn't counted.
    expect(screen.getByText("1 of 9")).toBeTruthy();
  });
  it("shows no empty text while loading, and shows errors", async () => {
    await setup({ libs: [], loading: true, error: "can't reach home" });
    expect(screen.queryByText(/Nothing here yet/)).toBeNull();
    expect(screen.getByText("can't reach home")).toBeTruthy();
  });
  it("toggles Needs you through the store", async () => {
    const { library } = await setup();
    await fireEvent.press(screen.getByRole("button", { name: "Needs you, 1" }));
    expect(library.setFilter).toHaveBeenCalledWith({ ...EMPTY_FILTER, need: true });
    expect(screen.getByText("2 of 9")).toBeTruthy();
  });
  it("picks a filter in the Filter sheet", async () => {
    const { library } = await setup();
    expect(screen.queryByTestId("filter-sheet")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Filter" }));
    await fireEvent.press(screen.getByRole("radio", { name: "Yours" }));
    expect(library.setFilter).toHaveBeenCalledWith({ ...EMPTY_FILTER, who: "yours" });
  });
  it("still offers every source under Where after picking one", async () => {
    const home = sourceLib("home", items);
    const work = sourceLib("work", [libItem("w1")]);
    const { library } = await setup({ libs: [work], allLibs: [home, work], filter: { ...EMPTY_FILTER, where: { source: "work" } } });
    await fireEvent.press(screen.getByRole("button", { name: /^Filter/ }));
    expect(screen.getByRole("radio", { name: "work" })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: "home" }));
    expect(library.setFilter).toHaveBeenCalledWith({ ...EMPTY_FILTER, where: { source: "home" } });
  });
  it("searches after typing stops", async () => {
    const { library } = await setup();
    await fireEvent.changeText(screen.getByLabelText("Find an artifact"), "check");
    expect(library.setFilter).not.toHaveBeenCalled();
    await waitFor(() => expect(library.setFilter).toHaveBeenCalledWith({ ...EMPTY_FILTER, q: "check" }));
  });
  it("regroups from Group by", async () => {
    await setup();
    expect(screen.queryByRole("header", { name: /^vm0/ })).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Group by: Date" }));
    await fireEvent.press(screen.getByRole("radio", { name: /^Client/ }));
    expect(screen.getByRole("button", { name: "Group by: Client" })).toBeTruthy();
    expect(screen.getByRole("header", { name: /^vm0/ })).toBeTruthy();
    expect(screen.getByTestId("row-a1")).toBeTruthy();
  });
  it("long-press opens the row's menu, which stars it in its source", async () => {
    const { library } = await setup();
    await fireEvent(screen.getByTestId("row-a1"), "longPress");
    expect(screen.getByRole("header", { name: "Checkout" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Star, Keep it at the top" }));
    expect(library.star).toHaveBeenCalledWith("home", "a1", true);
    expect(screen.queryByTestId("row-menu")).toBeNull();
  });
  it("Unpublish in the row's menu takes your artifact back, reloads its source and offers Undo", async () => {
    const library = fakeLibrary({ libs: [sourceLib("home", [...items, yourItem("u1", { kind: "upload", title: "Notes" })], { counts })] });
    const client = fakeClient({ "artifact-unpublish": () => ({ closed: [{ id: "p1" }] }), "artifact-publish": () => ({}) });
    const { Wrapper, toast } = shellWith(library, undefined, { home: { client } });
    const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
    await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
    await fireEvent(screen.getByTestId("row-a1"), "longPress");
    expect(screen.queryByTestId("row-unpublish")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Close" }));
    await fireEvent(screen.getByTestId("row-u1"), "longPress");
    await fireEvent.press(screen.getByTestId("row-unpublish"));
    await waitFor(() =>
      expect(toast).toHaveBeenCalledWith("Unpublished. Its public page is off.", expect.any(Function), expect.any(Number)),
    );
    expect(client.call).toHaveBeenCalledWith("artifact-unpublish", { params: { id: "u1" }, body: {} });
    expect(library.reload).toHaveBeenCalledWith("home");
    (toast.mock.calls[0]![1] as () => void)();
    await waitFor(() => expect(client.call).toHaveBeenCalledWith("artifact-publish", { params: { id: "u1" }, body: { open: ["p1"] } }));
  });
  it("opens a shared row on its copy link and hides Star and sharing actions", async () => {
    const shared = libItem("c_s1", {
      title: "Onboarding flow",
      author: "shared",
      shared_url: "https://home.example/s/slug-1",
      groups: { client: "shared", author: "shared" },
    });
    const { props } = await setup({ libs: [sourceLib("home", [shared], { counts })] });
    await fireEvent.press(screen.getByTestId("row-c_s1"));
    expect(props.onOpenLink).toHaveBeenCalledWith("https://home.example/s/slug-1");
    expect(props.onOpen).not.toHaveBeenCalled();
    await fireEvent(screen.getByTestId("row-c_s1"), "longPress");
    expect(screen.queryByRole("menuitem", { name: /^Star/ })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Copy link" })).toBeNull();
    expect(screen.getByRole("menuitem", { name: /Copy id/ })).toBeTruthy();
  });
  it("leaves a shared row as text when its link is no page of its source", async () => {
    const copy = (id: string, shared_url: string) => libItem(id, { title: id, author: "shared", shared_url });
    const rows = [copy("c_its", "https://pages.test/s/slug-1"), copy("c_other", "https://other.test/s/slug-1"), copy("c_none", "tel:1")];
    const library = fakeLibrary({ libs: [sourceLib("home", rows, { counts })] });
    const links_at = { files: [], pages: ["https://pages.test"] };
    const { client } = fakeClient({ version: { features: [], links_at }, shared: { items: [] }, drafts: { drafts: [] } });
    Object.assign(client, { baseUrl: "https://home.example" });
    await readVersion(client);
    const { Wrapper } = shellWith(library, undefined, { home: { signedIn: true, client } });
    const [onOpen, onOpenLink] = [jest.fn(), jest.fn()];
    const menu = { copyLink: jest.fn(), access: jest.fn() };
    await render(<LibraryScreen onOpen={onOpen} onOpenLink={onOpenLink} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
    for (const id of ["c_other", "c_none"]) {
      expect(screen.getByTestId(`row-${id}`).props.accessibilityRole).toBe("text");
      await fireEvent.press(screen.getByTestId(`row-${id}`));
    }
    expect([onOpen.mock.calls, onOpenLink.mock.calls]).toEqual([[], []]);
    await fireEvent.press(screen.getByTestId("row-c_its"));
    expect(onOpenLink).toHaveBeenCalledWith("https://pages.test/s/slug-1");
  });
  it("Copy link and Who can read go to the screen around it", async () => {
    const { props } = await setup();
    await fireEvent(screen.getByTestId("row-y1"), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Copy link, For people who already have access" }));
    expect(props.menu.copyLink).toHaveBeenCalledWith("home", "y1");
    await fireEvent(screen.getByTestId("row-y1"), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Agent access" }));
    expect(props.menu.access).toHaveBeenCalledWith("home", "y1");
  });
  it("signs in to a signed-out source from its band", async () => {
    const { props } = await setup({ libs: [sourceLib("home", items), sourceLib("work", [], { signedIn: false })] });
    await fireEvent.press(screen.getByRole("button", { name: "Sign in to work" }));
    expect(props.onSignIn).toHaveBeenCalledWith("work");
  });
  it("signed out of its only source, says so and offers Sign in there, never an empty library or a count of 0", async () => {
    const { props } = await setup({ libs: [sourceLib("home", [], { signedIn: false })] });
    expect(screen.getByText("You're signed out of home.")).toBeTruthy();
    expect(screen.getByRole("header", { name: "Library" })).toBeTruthy();
    expect(screen.queryByText(/Nothing here yet/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Sign in to home" }));
    expect(props.onSignIn).toHaveBeenCalledWith("home");
    // A control inside an accessible view can't be reached on iOS.
    for (let v = screen.getByRole("button", { name: "Sign in to home" }).parent; v; v = v.parent) expect(v.props.accessible).not.toBe(true);
  });
  it("signed out of every source, offers Sign in to each, whatever the filter", async () => {
    const libs = [sourceLib("home", [], { signedIn: false }), sourceLib("work", [], { signedIn: false })];
    const { props, library } = await setup({ libs });
    expect(screen.getByText("You're signed out of all your sources.")).toBeTruthy();
    expect(screen.getAllByRole("button", { name: /^Sign in to/ })).toHaveLength(2);
    await act(() => library.emit({ filter: { ...EMPTY_FILTER, q: "zzz" } }));
    await fireEvent.press(screen.getByRole("button", { name: "Sign in to work" }));
    expect(props.onSignIn).toHaveBeenCalledWith("work");
    expect(screen.queryByText(/^Nothing matches/)).toBeNull();
    expect(screen.queryByText(/0 of 0/)).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Clear" }));
    expect(library.setFilter).toHaveBeenLastCalledWith(EMPTY_FILTER);
  });
  it("signed out of the one source picked under Where, keeps the filter's message while another is signed in", async () => {
    const work = sourceLib("work", [], { signedIn: false });
    const filter = { ...EMPTY_FILTER, where: { source: "work" } };
    await setup({ libs: [work], allLibs: [sourceLib("home", items), work], filter });
    expect(screen.queryByText(/signed out of/)).toBeNull();
    expect(screen.getByText("Try another filter.")).toBeTruthy();
  });
  it("says nothing of signing in to all while a source has not loaded yet", async () => {
    const source = (id: string) => ({ id, name: id, url: `http://${id}.local`, addedAt: 0 });
    await setup({ libs: [sourceLib("work", [], { signedIn: false })] }, {}, [source("home"), source("work")]);
    expect(screen.queryByText(/signed out of/)).toBeNull();
  });
  it("still says it can't reach a signed-in source beside a signed-out one", async () => {
    await setup({ libs: [sourceLib("home", [], { reachable: false }), sourceLib("work", [], { signedIn: false })] });
    expect(screen.getByTestId("offline-line")).toBeTruthy();
    expect(screen.queryByText(/signed out of/)).toBeNull();
  });
  it("remembers Group by after the screen unmounts and mounts again", async () => {
    const library = fakeLibrary({ libs: [sourceLib("home", items, { counts })] });
    const { Wrapper } = shellWith(library);
    const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
    const first = await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Group by: Date" }));
    await fireEvent.press(screen.getByRole("radio", { name: /^Author/ }));
    await waitFor(() => expect(secureStore.setItemAsync).toHaveBeenCalledWith("cadenza.library.groupBy", "author"));
    await first.unmount();
    await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
    await waitFor(() => expect(screen.getByRole("button", { name: "Group by: Author" })).toBeTruthy());
    expect(screen.queryByRole("header", { name: /^vm0/ })).toBeNull();
  });
  it("shows the library by date to who chose None before", async () => {
    await secureStore.setItemAsync("cadenza.library.groupBy", "none");
    await setup();
    await waitFor(() => expect(screen.getByRole("button", { name: "Group by: Date" })).toBeTruthy());
  });
});

describe("LibraryScreen share requests", () => {
  const from = { id: "o_alex", handle: "alex", name: "Alex Le", server: "c.test" };
  const request = { id: "c1", from, state: "request", kind: "post", created_at: 0, updated_at: 0 };

  async function withRequests(answers: Record<string, unknown>, reachable = true) {
    const library = fakeLibrary({ libs: [{ ...sourceLib("home", items, { counts }), reachable }] });
    const fake = fakeClient(answers);
    const { Wrapper, toast, change } = shellWith(library, undefined, { home: { signedIn: true, client: fake.client } });
    const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
    await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
    return { ...fake, toast, change, library };
  }

  it("hides a request while signed out of every source, and shows it again after signing in", async () => {
    const { library } = await withRequests({ shared: () => ({ items: [request] }) });
    await screen.findByTestId("share-row-c1");
    const out = [sourceLib("home", [], { signedIn: false })];
    await act(() => library.emit({ libs: out, allLibs: out }));
    expect(screen.getByText("You're signed out of home.")).toBeTruthy();
    expect(screen.queryByTestId("share-row-c1")).toBeNull();
    expect(screen.queryByRole("header", { name: "Share requests" })).toBeNull();
    const back = [sourceLib("home", items, { counts })];
    await act(() => library.emit({ libs: back, allLibs: back }));
    expect(screen.getByTestId("share-row-c1")).toBeTruthy();
  });

  it("leaves requests out of Archived", async () => {
    const { library } = await withRequests({ shared: () => ({ items: [request] }) });
    await screen.findByTestId("share-row-c1");
    await act(() => library.emit({ filter: { ...EMPTY_FILTER, also: ["archived"] } }));
    expect(screen.queryByTestId("share-row-c1")).toBeNull();
  });

  it("keeps requests out of artifact search and restores them on clear", async () => {
    await withRequests({ shared: () => ({ items: [request] }) });
    await screen.findByTestId("share-row-c1");
    const search = screen.getByTestId("search");
    await fireEvent.changeText(search, "missing");
    expect(screen.queryByTestId("share-row-c1")).toBeNull();
    await fireEvent.changeText(search, "");
    expect(screen.getByTestId("share-row-c1")).toBeTruthy();
  });

  it("shows a request above the artifacts, declines it, and undoes from the message", async () => {
    let waiting = true;
    const { call, toast } = await withRequests({
      shared: () => ({ items: waiting ? [request] : [] }),
      "shared-decide": () => {
        waiting = false;
        return { ...request, state: "declined" };
      },
      "shared-undo": () => {
        waiting = true;
        return request;
      },
    });
    expect(await screen.findByText("Alex Le wants to share an artifact")).toBeTruthy();
    expect(screen.getByText(/^@alex on c\.test · /).props.numberOfLines).toBeUndefined();
    // The row opens the request in a sheet.
    await fireEvent.press(screen.getByTestId("share-row-c1"));
    await fireEvent.press(screen.getByRole("button", { name: "Decline" }));
    await waitFor(() => expect(screen.queryByText("Alex Le wants to share an artifact")).toBeNull());
    expect(call).toHaveBeenCalledWith("shared-decide", { params: { id: "c1" }, body: { decision: "decline" } });
    expect(toast).toHaveBeenCalledWith("Declined. Alex Le won't be told", expect.any(Function));
    const undo = toast.mock.calls[0]?.[1] as () => void;
    undo();
    expect(await screen.findByText("Alex Le wants to share an artifact")).toBeTruthy();
    expect(call).toHaveBeenCalledWith("shared-undo", { params: { id: "c1" } });
  });

  it("says on a shared row who sent it", async () => {
    const accepted = { ...request, state: "accepted", title: "Team trip" };
    const { library } = await withRequests({ shared: () => ({ items: [accepted] }) });
    const libs = [sourceLib("home", [libItem("c1", { title: "Team trip", author: "shared" }), yourItem("c2")], { counts })];
    await act(() => library.emit({ libs, allLibs: libs }));
    expect(await screen.findByRole("button", { name: /^Team trip, from Alex Le, / })).toBeTruthy();
    expect(screen.getAllByText("Alex Le")).toHaveLength(1);
    expect(screen.queryByTestId("share-row-c1")).toBeNull();
  });

  it("loads again on a share event, and on pull", async () => {
    const shared = (c: { mock: { calls: unknown[][] } }) => c.mock.calls.filter((x) => x[0] === "shared").length;
    let list: unknown[] = [];
    const { call, change } = await withRequests({ shared: () => ({ items: list }) });
    await waitFor(() => expect(shared(call)).toBe(1));
    list = [request];
    change("home", "thread.updated");
    expect(shared(call)).toBe(1);
    change("home", "share.requested");
    expect(await screen.findByText("Alex Le wants to share an artifact")).toBeTruthy();
    await act(() => screen.getByTestId("library").props.refreshControl.props.onRefresh());
    await waitFor(() => expect(shared(call)).toBe(3));
  });

  it("loads again when changes may have been missed", async () => {
    const shared = (c: { mock: { calls: unknown[][] } }) => c.mock.calls.filter((x) => x[0] === "shared").length;
    let list: unknown[] = [];
    const { call, change } = await withRequests({ shared: () => ({ items: list }) });
    await waitFor(() => expect(shared(call)).toBe(1));
    list = [request];
    change("home");
    expect(await screen.findByText("Alex Le wants to share an artifact")).toBeTruthy();
  });

  it("keeps a new request when the first, older answer comes last", async () => {
    let late = () => {};
    let asked = 0;
    const { change } = await withRequests({
      shared: () => (++asked > 1 ? { items: [request] } : new Promise((go) => (late = () => go({ items: [] })))),
    });
    await waitFor(() => expect(asked).toBe(1));
    change("home");
    expect(await screen.findByText("Alex Le wants to share an artifact")).toBeTruthy();
    await act(async () => late());
    expect(screen.queryByText("Alex Le wants to share an artifact")).toBeTruthy();
  });

  it("says when the requests didn't load", async () => {
    await withRequests({ shared: new PlainError("can't reach home") });
    expect(await screen.findByText("Can't reach home.")).toBeTruthy();
  });

  it("loads the requests by itself after a start without the server", async () => {
    jest.useFakeTimers();
    try {
      let up = false;
      const { call } = await withRequests({
        shared: () => {
          if (!up) throw new ApiError("offline", "Can't reach the Cadenza server.", 0);
          return { items: [request] };
        },
      });
      const asked = () => call.mock.calls.filter((c) => c[0] === "shared").length;
      await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
      expect(screen.getByText("Can't reach the Cadenza server.")).toBeTruthy();
      await act(async () => void (await jest.advanceTimersByTimeAsync(2000)));
      expect(asked()).toBe(2);
      up = true;
      await act(async () => void (await jest.advanceTimersByTimeAsync(4000)));
      expect(screen.getByTestId("share-row-c1")).toBeTruthy();
      expect(screen.queryByText("Can't reach the Cadenza server.")).toBeNull();
      await act(async () => void (await jest.advanceTimersByTimeAsync(120_000)));
      expect(asked()).toBe(3);
    } finally {
      jest.useRealTimers();
    }
  });

  it.each([
    ["the only server", 1, "This server moved to notes.example.com."],
    ["one of two servers", 2, "Home moved to notes.example.com."],
  ])("says where %s moved, in place of that it can't be reached", async (_name, count, words) => {
    const libs = [{ ...sourceLib("home", []), reachable: false }, sourceLib("work", items)].slice(0, count);
    const list = [HOME, { ...HOME, id: "work", name: "Work", url: "https://work.example" }].slice(0, count);
    const library = fakeLibrary({ libs });
    const { client } = fakeClient({ shared: new PlainError("can't reach home") });
    const conns = { home: { signedIn: true, client } };
    const { Wrapper, nav } = shellWith(library, list, conns, undefined, { movedTo: { home: "https://notes.example.com" } });
    const menu = { copyLink: jest.fn(), access: jest.fn() };
    await render(<LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
    expect(screen.getByText(words)).toBeTruthy();
    await act(async () => undefined);
    expect(screen.queryByText(/^Can't reach/)).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Use this address" }));
    expect(nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source", url: HOME.url, trusted: true } });
  });

  it.each([
    ["a server that moved", { home: "https://notes.example.com" }, undefined],
    ["one that didn't", {}, "Can't reach home."],
  ])("leaves the line that a server doesn't answer to the notice for %s", async (_name, movedTo, line) => {
    const libs = [sourceLib("home", []), sourceLib("work", items)];
    const list = [HOME, { ...HOME, id: "work", name: "Work", url: "https://work.example" }];
    // The old address gives no answer, to the questions for changes either.
    const conns = { home: { signedIn: true, client: fakeClient({}).client, sync: { getState: () => ({ connection: "offline" }) } } };
    const { Wrapper } = shellWith(fakeLibrary({ libs }), list, conns, undefined, { movedTo });
    const menu = { copyLink: jest.fn(), access: jest.fn() };
    await render(<LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
    await act(async () => undefined);
    expect(screen.queryByTestId("moved-home") !== null).toBe(!line);
    expect(screen.queryByTestId("offline-line")?.props.children).toBe(line);
  });

  it("says a source is unreachable once, not again for its requests", async () => {
    await withRequests({ shared: new PlainError("can't reach home") }, false);
    expect(await screen.findByTestId("offline-line")).toBeTruthy();
    expect(screen.getAllByText("Can't reach home.")).toEqual([screen.getByTestId("offline-line")]);
  });
});

describe("LibraryScreen scrolling", () => {
  const layout = { nativeEvent: { layout: { x: 0, y: 0, width: 400, height: 800 } } };
  const scrolled = (y: number) => ({
    nativeEvent: { contentOffset: { x: 0, y }, contentSize: { width: 400, height: 3000 }, layoutMeasurement: { width: 400, height: 800 } },
  });

  it("says nothing matches a search, with what search looks at, and shows no empty source bands", async () => {
    await setup({ libs: [sourceLib("home", []), sourceLib("work", [])], filter: { ...EMPTY_FILTER, q: "zzzqq" } });
    expect(screen.getByText("Nothing matches “zzzqq”.")).toBeTruthy();
    expect(screen.getByText("Every word has to match. Try fewer words, or only the start of one.")).toBeTruthy();
    expect(screen.queryByRole("header", { name: /^home, / })).toBeNull();
    expect(screen.queryByRole("header", { name: /^work, / })).toBeNull();
  });
  it("says in a search that a source still reads older artifacts, also when nothing matches", async () => {
    const line = "Search is still catching up on older artifacts.";
    const reading = sourceLib("work", [], { view: { ...EMPTY_VIEW, stillReading: true } });
    const filter = { ...EMPTY_FILTER, q: "zzzqq" };
    const { library } = await setup({ libs: [sourceLib("home", []), reading], filter });
    expect(screen.getByText(line)).toBeTruthy();
    const libs = [sourceLib("home", []), sourceLib("work", [])];
    await act(() => library.emit({ libs, allLibs: libs }));
    expect(screen.queryByText(line)).toBeNull();
  });
  it("comes back where you left it: keeps the offset and scrolls there once the rows are laid out", async () => {
    const to = jest.spyOn(FlatList.prototype, "scrollToOffset").mockImplementation(() => undefined);
    const keep = { current: 0 };
    await setup(undefined, { scroll: keep });
    await fireEvent.scroll(screen.getByTestId("library"), scrolled(1500));
    expect(keep.current).toBe(1500);
    await screen.unmount();
    await setup(undefined, { scroll: keep });
    const list = screen.getByTestId("library");
    await fireEvent(list, "layout", layout);
    await fireEvent(list, "contentSizeChange", 400, 1800);
    expect(to).toHaveBeenLastCalledWith({ offset: 1000, animated: false });
    await fireEvent(list, "contentSizeChange", 400, 3000);
    expect(to).toHaveBeenLastCalledWith({ offset: 1500, animated: false });
    await fireEvent(list, "contentSizeChange", 400, 3200);
    expect(to).toHaveBeenCalledTimes(2);
    to.mockRestore();
  });
  it("holds the rows you read when one comes in above, but not while the head is on screen", async () => {
    await setup();
    const list = screen.getByTestId("library");
    const held = () => list.props.maintainVisibleContentPosition;
    await fireEvent(screen.getByTestId("library-head"), "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 400, height: 300 } } });
    expect(held()).toBeUndefined();
    await fireEvent.scroll(list, scrolled(200));
    expect(held()).toBeUndefined();
    await fireEvent.scroll(list, scrolled(900));
    // The list's own head is its first child.
    expect(held()).toEqual({ minIndexForVisible: 1 });
    await fireEvent.scroll(list, scrolled(0));
    expect(held()).toBeUndefined();
  });
  it("stops going back once you scroll yourself", async () => {
    const to = jest.spyOn(FlatList.prototype, "scrollToOffset").mockImplementation(() => undefined);
    await setup(undefined, { scroll: { current: 1500 } });
    const list = screen.getByTestId("library");
    await fireEvent(list, "layout", layout);
    await fireEvent(list, "scrollBeginDrag", scrolled(0));
    await fireEvent(list, "contentSizeChange", 400, 3000);
    expect(to).not.toHaveBeenCalled();
    to.mockRestore();
  });
  it("stops going back once you touch the list, and renders enough rows at first to reach the kept place", async () => {
    const to = jest.spyOn(FlatList.prototype, "scrollToOffset").mockImplementation(() => undefined);
    await setup(undefined, { scroll: { current: 1500 } });
    const list = screen.getByTestId("library");
    expect(list.props.initialNumToRender).toBe(37);
    await fireEvent(list, "layout", layout);
    await fireEvent(list, "touchStart");
    await fireEvent(list, "contentSizeChange", 400, 3000);
    expect(to).not.toHaveBeenCalled();
    to.mockRestore();
  });
});

it("opens the right source settings from the 80% notice", async () => {
  const { client } = fakeClient({
    usage: { artifacts: 8000, max_artifacts: 10000, bytes: 0, max_bytes: 0, limits: { streams: 77 } },
    shared: { items: [] },
    drafts: { drafts: [] },
  });
  const { Wrapper, nav } = shellWith(fakeLibrary({ libs: [sourceLib("home", items, { counts })] }), undefined, {
    home: { signedIn: true, client },
  });
  await render(
    <LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={{ copyLink: jest.fn(), access: jest.fn() }} />,
    { wrapper: Wrapper },
  );
  const link = screen.getByRole("link", { name: "Artifacts: 80% used · Settings" });
  expect(link).toHaveStyle({ minHeight: 44, paddingHorizontal: 16 });
  await fireEvent.press(link);
  expect(nav).toHaveBeenCalledWith({ type: "push", screen: { name: "source-setting", source: "home", page: "server" } });
});

it("reads usage after reconnect if the library opened offline", async () => {
  let online = false;
  const { client } = fakeClient({
    usage: () => {
      if (!online) throw new PlainError("offline");
      return { artifacts: 5, max_artifacts: 5, bytes: 0, max_bytes: 0 };
    },
    shared: { items: [] },
    drafts: { drafts: [] },
  });
  const onChange = jest.fn((_tell: () => void) => () => {});
  const { Wrapper } = shellWith(fakeLibrary({ libs: [sourceLib("home", items, { counts })] }), undefined, {
    home: { signedIn: true, client, sync: { onChange } },
  });
  await render(
    <LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={{ copyLink: jest.fn(), access: jest.fn() }} />,
    { wrapper: Wrapper },
  );
  online = true;
  await act(async () => onChange.mock.calls.forEach(([tell]) => tell()));
  expect(screen.getByText(/limit reached/)).toBeTruthy();
});

it("reads the address on a namesake's sign-in button", async () => {
  const { props } = await setup({
    libs: [
      sourceLib("home", items),
      sourceLib("work", [], { source: { id: "work", name: "home", host: "home.test:9090" }, signedIn: false }),
    ],
  });
  await fireEvent.press(screen.getByRole("button", { name: /Sign in to home.*home.test:9090/ }));
  expect(props.onSignIn).toHaveBeenCalledWith("work");
});

it("keeps a namesake's address visible beside a starred item with large text", async () => {
  textAt(1.8);
  try {
    const home = sourceLib("home", [libItem("pin1", { starred: true })]);
    const other = sourceLib("other", [], { source: { id: "other", name: "home", host: "other.example:9090" } });
    await setup({ libs: [home, other] });
    const row = screen.getByTestId("row-pin1");
    expect(row.props.accessibilityLabel).toContain("home.example");
    expect(within(row).getByText(/home.example/).props.numberOfLines).toBeUndefined();
  } finally {
    textAt(1);
  }
});

it("names the address in the tag of a filter by one of two namesakes", async () => {
  const lib = (id: string) => sourceLib(id, items, { source: { id, name: "Home", host: `${id}.example:9090` } });
  await setup({ libs: [lib("home")], allLibs: [lib("home"), lib("other")], filter: { ...EMPTY_FILTER, where: { source: "home" } } });
  expect(screen.getByRole("button", { name: "Remove Home (home.example:9090)" })).toBeTruthy();
});
