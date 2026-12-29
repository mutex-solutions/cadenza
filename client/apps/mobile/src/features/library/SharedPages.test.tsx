import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { EMPTY_FILTER, type LibraryFilter } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { SharedItem } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
import { held } from "../../test/share";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { fakeClient } from "../../test/source";
import { LibraryScreen } from "./LibraryScreen";

const from = { id: "o_long", handle: "long", name: "Long Nguyen", server: "c.test" };
const page: SharedItem = {
  id: "cp1",
  what: "page",
  from,
  state: "accepted",
  kind: "post",
  title: "The plan for March",
  version: 3,
  link: "https://c.test/p/plan-x7",
  created_at: 0,
  updated_at: 0,
};
const received: LibraryFilter = { ...EMPTY_FILTER, who: "shared" };
const NOTHING = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
const FEATURES = ["several-links", "give", "remove-received"];

async function open(filter: LibraryFilter, items: SharedItem[] = [page], features = FEATURES, links_at?: object) {
  let listed = items;
  const library = fakeLibrary({ libs: [sourceLib("home", filter.who === "all" ? [libItem("a1", { title: "Checkout" })] : [])], filter });
  const fake = fakeClient({
    version: () => ({ version: "1", features, links_at }),
    shared: () => ({ items: listed }),
    "shared-remove": () => {
      listed = [];
      return {};
    },
    "shared-undo": () => {
      listed = items;
      return {};
    },
    "shared-report": () => ({}),
  });
  if (links_at) Object.assign(fake.client, { baseUrl: "https://home.example" });
  const { Wrapper, toast, change } = shellWith(library, undefined, { home: { signedIn: true, client: fake.client } });
  const onOpenLink = jest.fn();
  await render(
    <LibraryScreen onOpen={jest.fn()} onOpenLink={onOpenLink} onSignIn={jest.fn()} menu={{ copyLink: jest.fn(), access: jest.fn() }} />,
    { wrapper: Wrapper },
  );
  const listOnServer = (now: SharedItem[]) => void (listed = now);
  return { ...fake, toast, onOpenLink, library, change, listOnServer };
}

describe("Public pages in Shared with you", () => {
  it("lists a page somebody told you about, and opens it at its address", async () => {
    const { onOpenLink, call } = await open(received);
    await fireEvent.press(await screen.findByRole("button", { name: "The plan for March, From Long Nguyen · public page · version 3" }));
    expect(onOpenLink).toHaveBeenCalledWith("https://c.test/p/plan-x7");
    expect(call).toHaveBeenCalledWith("shared", { query: { pages: true } });
    // The page is there, so nothing says the list is empty.
    expect(screen.queryByTestId("library-empty")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("doesn't open a page that is not where its source has pages", async () => {
    const places = { files: [], pages: ["https://pages.test"] };
    const { onOpenLink } = await open(received, [page, { ...page, id: "cp2", link: "https://pages.test/p/x" }], FEATURES, places);
    await waitFor(() => expect(screen.getByTestId("shared-page-cp1").props.accessibilityRole).toBe("text"));
    await fireEvent.press(screen.getByTestId("shared-page-cp1"));
    expect(onOpenLink).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByTestId("shared-page-cp2"));
    expect(onOpenLink).toHaveBeenCalledWith("https://pages.test/p/x");
    await fireEvent(screen.getByTestId("shared-page-cp1"), "longPress");
    expect(await screen.findByTestId("shared-page-report")).toBeTruthy();
  });

  it("opens the page's menu when its row is held", async () => {
    await open(received);
    await fireEvent(await screen.findByTestId("shared-page-cp1"), "longPress");
    expect(await screen.findByTestId("shared-page-report")).toBeTruthy();
    expect(screen.getByTestId("shared-page-remove")).toBeTruthy();
  });

  it("counts the page among what is shown", async () => {
    await open(received);
    await screen.findByTestId("shared-page-cp1");
    expect(screen.getByText("1 of 1")).toBeTruthy();
    // The number never stands alone on the next line.
    expect(screen.getByText(/version\u00a03/, { normalizer: (text) => text })).toBeTruthy();
    expect(screen.getByRole("header", { name: /^Library, 1\b/ })).toBeTruthy();
  });

  it("asks an older server for copies only", async () => {
    const { call } = await open(received, [], ["several-links"]);
    await waitFor(() => expect(call).toHaveBeenCalledWith("shared", { query: {} }));
    expect(screen.queryByTestId("shared-pages")).toBeNull();
  });

  it("keeps pages out of every other list, and a search finds them by title", async () => {
    const { library, call } = await open(EMPTY_FILTER);
    await waitFor(() => expect(call).toHaveBeenCalledWith("shared", { query: { pages: true } }));
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
    await act(() => library.emit({ filter: { ...received, q: "march plan" } }));
    expect(screen.getByTestId("shared-page-cp1")).toBeTruthy();
    await act(() => library.emit({ filter: { ...received, q: "april" } }));
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
    await act(() => library.emit({ filter: { ...received, star: true } }));
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
  });

  it("leaves a page not answered yet, and copies, to where they are shown", async () => {
    const { call } = await open(received, [
      { ...page, state: "request", title: undefined },
      { ...page, id: "c2", what: "copy" },
    ]);
    expect(await screen.findByTestId("share-row-cp1")).toBeTruthy();
    expect(call).toHaveBeenCalledWith("shared", { query: { pages: true } });
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
    expect(screen.queryByTestId("shared-page-c2")).toBeNull();
  });

  it("removes a page from its menu, and Undo brings it back", async () => {
    const { call, toast } = await open(received);
    await fireEvent.press(await screen.findByTestId("shared-page-menu-cp1"));
    await fireEvent.press(await screen.findByTestId("shared-page-remove"));
    await waitFor(() => expect(screen.queryByTestId("shared-page-cp1")).toBeNull());
    expect(call).toHaveBeenCalledWith("shared-remove", { params: { id: "cp1" } });
    const undo = toast.mock.calls.at(-1)?.[1] as () => void;
    await act(async () => undo());
    expect(await screen.findByTestId("shared-page-cp1")).toBeTruthy();
  });

  it("reports the version that is listed", async () => {
    const { call } = await open(received);
    await fireEvent.press(await screen.findByTestId("shared-page-menu-cp1"));
    await fireEvent.press(await screen.findByTestId("shared-page-report"));
    await fireEvent.press(await screen.findByTestId("report-send"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("shared-report", { params: { id: "cp1" }, body: { reason: "", version: 3 } }));
  });

  it("lets go of a page the moment it is unpublished", async () => {
    const { change, listOnServer } = await open(received);
    await screen.findByTestId("shared-page-cp1");
    listOnServer([]);
    await act(async () => change("home", "copy.taken_back"));
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
  });

  it("asks again for the list of a server that restarts, and does not call it empty", async () => {
    let up = false;
    const library = fakeLibrary({ libs: [sourceLib("home", [])], filter: received });
    const { client } = fakeClient({
      version: () => {
        if (!up) throw new ApiError("unavailable", "starting", 503);
        return { features: FEATURES };
      },
      shared: (o: unknown) => ({ items: (o as { query: { pages?: boolean } }).query.pages ? [page] : [] }),
    });
    const { Wrapper } = shellWith(library, undefined, { home: { signedIn: true, client } });
    jest.useFakeTimers();
    await render(<LibraryScreen {...NOTHING} />, { wrapper: Wrapper });
    await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
    expect(screen.getByText("Starting.")).toBeTruthy();
    up = true;
    await act(async () => void (await jest.advanceTimersByTimeAsync(2000)));
    jest.useRealTimers();
    expect(screen.getByTestId("shared-page-cp1")).toBeTruthy();
  });
});

describe("Shared with you, when one of two sources is signed out", () => {
  async function two() {
    const libs = [sourceLib("work", []), sourceLib("club", [])];
    const library = fakeLibrary({ libs, filter: received });
    const answer: { next?: Promise<{ items: SharedItem[] }> } = {};
    const { client: work } = fakeClient({
      version: () => ({ features: FEATURES }),
      shared: () => answer.next ?? { items: [page, { ...page, id: "cp2", state: "request", title: undefined }] },
    });
    const { client: club } = fakeClient({ version: () => ({ features: FEATURES }), shared: () => ({ items: [] }) });
    const s = shellWith(library, undefined, { work: { signedIn: true, client: work }, club: { signedIn: true, client: club } });
    await render(<LibraryScreen {...NOTHING} />, { wrapper: s.Wrapper });
    await screen.findByTestId("shared-page-cp1");
    const signOut = async () => {
      s.reconnect("work", { signedIn: false });
      await act(() => library.emit({ libs: [{ ...libs[0]!, signedIn: false }, libs[1]!] }));
    };
    const signIn = async (client: unknown) => {
      s.reconnect("work", { signedIn: true, client });
      await act(async () => library.emit({ libs: [...libs] }));
    };
    return { ...s, answer, signOut, signIn };
  }

  it("shows nothing that source sent, also when an answer comes after it", async () => {
    const s = await two();
    const late = held<{ items: SharedItem[] }>();
    s.answer.next = late.promise;
    await act(async () => s.change("work", "shared.changed"));
    await s.signOut();
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
    expect(screen.queryByTestId("share-row-cp2")).toBeNull();
    await act(async () => late.resolve({ items: [page] }));
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
  });

  it("shows whoever signs in there next nothing of the person before", async () => {
    const s = await two();
    const late = held<{ items: SharedItem[] }>();
    s.answer.next = late.promise;
    await act(async () => s.change("work", "shared.changed"));
    await s.signOut();
    // Their own list is not there yet.
    const { client } = fakeClient({ version: () => ({ features: FEATURES }), shared: () => new Promise(() => undefined) });
    await s.signIn(client);
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
    await act(async () => late.resolve({ items: [page] }));
    expect(screen.queryByTestId("shared-page-cp1")).toBeNull();
  });

  it("closes what was open about it", async () => {
    const s = await two();
    await fireEvent.press(screen.getByTestId("shared-page-menu-cp1"));
    expect(screen.getByTestId("shared-page-report")).toBeTruthy();
    await s.signOut();
    expect(screen.queryByTestId("shared-page-report")).toBeNull();
    await s.signIn(fakeClient({ version: () => ({ features: FEATURES }), shared: () => ({ items: [] }) }).client);
    expect(screen.queryByTestId("shared-page-report")).toBeNull();
  });
});
