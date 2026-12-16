import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { EMPTY_FILTER, type SourcesLibraryState } from "@cadenza/app-state";
import { fakeLibrary, libItem, shellWith, sourceLib, yourItem } from "../../test/library";
import { LibraryScreen, type LibraryScreenProps } from "./LibraryScreen";

const items = [libItem("a1", { title: "Checkout", open_questions: 1 }), yourItem("y1", { title: "Sketch" })];
const counts = { total: 9, matching: 2, needs_you: 1, starred: 0, machines: [], authors: [] };

async function setup(
  state: Partial<SourcesLibraryState> = { libs: [sourceLib("home", items, { counts })] },
  extra: Partial<LibraryScreenProps> = {},
) {
  const library = fakeLibrary(state);
  const { Wrapper, toast } = shellWith(library);
  const props = {
    onOpen: jest.fn(),
    onOpenLink: jest.fn(),
    onSignIn: jest.fn(),
    menu: { share: jest.fn(), access: jest.fn() },
    ...extra,
  };
  await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
  return { library, props, toast };
}

describe("LibraryScreen", () => {
  it("shows the title with the server's totals, headings and rows", async () => {
    await setup();
    expect(screen.getByRole("header", { name: "Library, 9, 1 needs you" })).toBeTruthy();
    expect(screen.getByRole("header", { name: "Yours, canvases and uploads you added" })).toBeTruthy();
    expect(screen.getByRole("header", { name: "vm0, online · 1 session" })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Checkout, 1 round, Asks a question/ })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Needs you, 1" })).toBeTruthy();
  });
  it("opens a row in its source", async () => {
    const { props } = await setup();
    await fireEvent.press(screen.getByTestId("row-a1"));
    expect(props.onOpen).toHaveBeenCalledWith("home", "a1");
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
  it("loads more from every source at the end", async () => {
    const { library } = await setup({ libs: [sourceLib("home", items), sourceLib("work", [])] });
    await fireEvent(screen.getByTestId("library"), "endReached");
    expect(library.loadMore).toHaveBeenCalledWith("home");
    expect(library.loadMore).toHaveBeenCalledWith("work");
  });
  it("says the library is empty", async () => {
    await setup({ libs: [sourceLib("home", [])] });
    expect(screen.getByText("Nothing here yet. What your agents show you appears here.")).toBeTruthy();
  });
  it("says what the filter found nothing for", async () => {
    await setup({ libs: [sourceLib("home", [])], filter: { ...EMPTY_FILTER, star: true } });
    expect(screen.getByText("Nothing starred")).toBeTruthy();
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
  it("searches after typing stops", async () => {
    const { library } = await setup();
    await fireEvent.changeText(screen.getByLabelText("Find an artifact"), "check");
    expect(library.setFilter).not.toHaveBeenCalled();
    await waitFor(() => expect(library.setFilter).toHaveBeenCalledWith({ ...EMPTY_FILTER, q: "check" }));
  });
  it("regroups from Group by", async () => {
    await setup();
    await fireEvent.press(screen.getByRole("button", { name: "Group by: Machine" }));
    await fireEvent.press(screen.getByRole("radio", { name: /^None/ }));
    expect(screen.getByRole("button", { name: "Group by: None" })).toBeTruthy();
    expect(screen.queryByRole("header", { name: /^vm0/ })).toBeNull();
    expect(screen.getByTestId("row-a1")).toBeTruthy();
  });
  it("long-press opens the row's menu, which stars it in its source", async () => {
    const { library } = await setup();
    await fireEvent(screen.getByTestId("row-a1"), "longPress");
    expect(screen.getByRole("header", { name: "Checkout" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Star" }));
    expect(library.star).toHaveBeenCalledWith("home", "a1", true);
    expect(screen.queryByTestId("row-menu")).toBeNull();
  });
  it("opens a shared row on its copy link and hides Star and sharing actions", async () => {
    const shared = libItem("c_s1", {
      title: "Onboarding flow",
      author: "shared",
      shared_url: "https://home.example/s/slug-1",
      groups: { machine: "shared", author: "shared" },
    });
    const { props } = await setup({ libs: [sourceLib("home", [shared], { counts })] });
    await fireEvent.press(screen.getByTestId("row-c_s1"));
    expect(props.onOpenLink).toHaveBeenCalledWith("https://home.example/s/slug-1");
    expect(props.onOpen).not.toHaveBeenCalled();
    await fireEvent(screen.getByTestId("row-c_s1"), "longPress");
    expect(screen.queryByRole("menuitem", { name: "Star" })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Share…" })).toBeNull();
    expect(screen.getByRole("menuitem", { name: /Copy id/ })).toBeTruthy();
  });
  it("Share and Who can read go to the screen around it", async () => {
    const { props } = await setup();
    await fireEvent(screen.getByTestId("row-y1"), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Share…" }));
    expect(props.menu.share).toHaveBeenCalledWith("home", "y1");
    await fireEvent(screen.getByTestId("row-y1"), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Who can read" }));
    expect(props.menu.access).toHaveBeenCalledWith("home", "y1");
  });
  it("signs in to a signed-out source from its band", async () => {
    const { props } = await setup({ libs: [sourceLib("home", items), sourceLib("work", [], { signedIn: false })] });
    await fireEvent.press(screen.getByRole("button", { name: "Sign in to work" }));
    expect(props.onSignIn).toHaveBeenCalledWith("work");
  });
});
