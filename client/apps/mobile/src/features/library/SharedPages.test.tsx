import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { EMPTY_FILTER, type LibraryFilter } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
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
const FEATURES = ["several-links", "give", "remove-received"];

async function open(filter: LibraryFilter, items: SharedItem[] = [page], features = FEATURES) {
  let listed = items;
  const library = fakeLibrary({ libs: [sourceLib("home", filter.who === "all" ? [libItem("a1", { title: "Checkout" })] : [])], filter });
  const fake = fakeClient({
    version: () => ({ version: "1", features }),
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
  const { Wrapper, toast } = shellWith(library, undefined, { home: { signedIn: true, client: fake.client } });
  const onOpenLink = jest.fn();
  await render(
    <LibraryScreen onOpen={jest.fn()} onOpenLink={onOpenLink} onSignIn={jest.fn()} menu={{ copyLink: jest.fn(), access: jest.fn() }} />,
    { wrapper: Wrapper },
  );
  return { ...fake, toast, onOpenLink, library };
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

  it("counts the page among what is shown", async () => {
    await open(received);
    await screen.findByTestId("shared-page-cp1");
    expect(screen.getByText("1 of 1")).toBeTruthy();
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
});
