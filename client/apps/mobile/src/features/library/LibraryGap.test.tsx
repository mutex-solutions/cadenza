// Space between the library header's last visible edge and the first artifact frame.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { StyleSheet, type ViewStyle } from "react-native";
import { EMPTY_FILTER } from "@cadenza/app-state";
import { ShellContext, useShell } from "../../app/shell";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { fakeClient } from "../../test/source";
import { LibraryScreen } from "./LibraryScreen";

beforeEach(() => void jest.useFakeTimers({ now: 60_000 }));
afterEach(() => void jest.useRealTimers());

const none = () => undefined;
const from = { id: "o1", handle: "sam", name: "Sam", server: "home.example" };
const request = { id: "r", from, state: "request", kind: "post", created_at: 0, updated_at: 0 };
const page = { ...request, id: "p", what: "page", state: "accepted", title: "Plan", link: "https://home.example/p/plan" };

interface Options {
  notify?: "ask" | "blocked";
  draft?: boolean;
  moved?: boolean;
  search?: boolean;
  shares?: (typeof request)[];
}

const cases: (Options & { label: string; last: string })[] = [
  { label: "moved source", last: "moved-work", moved: true },
  { label: "moved source during search", last: "moved-work", moved: true, search: true },
  { label: "draft below a moved source", last: "draft-d", moved: true, draft: true },
  { label: "ask", last: "notify-card", notify: "ask" },
  { label: "blocked", last: "notify-card", notify: "blocked" },
  { label: "draft", last: "draft-d", draft: true },
  { label: "matching draft", last: "draft-d", draft: true, search: true },
  { label: "request", last: "share-row-r", shares: [request] },
  { label: "page", last: "shared-page-p", shares: [page] },
  { label: "page after request", last: "shared-page-p", shares: [request, page] },
  { label: "search hiding the card", last: "filter-result", search: true, notify: "ask" },
];

async function open({ notify, draft, moved, search, shares = [] }: Options, grouped = false) {
  const filter = { ...EMPTY_FILTER, q: search ? "Plan" : "" };
  if (shares.includes(page)) filter.who = "shared";
  const library = fakeLibrary({ libs: [sourceLib("home", [libItem("a", { title: "Plan" })])], filter });
  if (grouped) Object.assign(library, { grouping: "client" });
  const { client } = fakeClient({
    version: { features: ["give", "several-links"] },
    shared: { items: shares },
    drafts: { drafts: draft ? [{ id: "d", title: "Plan notes", updated_at: 1 }] : [] },
  });
  const home = { id: "home", name: "Home", url: "https://home.example", addedAt: 0 };
  const list = moved ? [home, { ...home, id: "work", name: "Work", url: "https://work.example" }] : undefined;
  const about = moved ? { movedTo: { work: "https://new.example" } } : undefined;
  const { Wrapper } = shellWith(library, list, { home: { signedIn: true, client } }, undefined, about);
  function Library() {
    const shell = useShell();
    const card = notify === "blocked" ? { kind: notify, sources: ["home"] } : { kind: "ask" as const, source: "home" };
    const prompt = notify ? { card, look: none, turnOn: none, notNow: none, openSettings: none } : undefined;
    return (
      <ShellContext.Provider value={{ ...shell, notify: prompt }}>
        <LibraryScreen onOpen={none} onOpenLink={none} onSignIn={none} menu={{ copyLink: none, access: none }} />
      </ShellContext.Provider>
    );
  }
  await render(<Library />, { wrapper: Wrapper });
}

function headerPadding() {
  const header = StyleSheet.flatten(screen.getByTestId("library-head").props.style) as ViewStyle | undefined;
  return Number(header?.paddingBottom ?? 0);
}

it.each(cases)("leaves one gap above the first artifact after $label", async (example) => {
  await open(example);
  if (example.moved) expect(screen.getByTestId("moved-work")).toBeTruthy();
  if (example.shares?.includes(request)) expect(screen.getByTestId("share-row-r")).toBeTruthy();
  const last = screen.getByTestId(example.last);
  const filter = example.last === "filter-result";
  const frame = example.last === "notify-card" || example.last === "moved-work" || filter ? last : last.parent!;
  const head = screen.getByTestId("library-head");
  const block = head.children.at(-1);
  expect(block).toBe(frame.parent === head ? frame : frame.parent);
  const wrapper = frame.parent === head ? undefined : (StyleSheet.flatten(frame.parent!.props.style) as ViewStyle | undefined);
  const edge = StyleSheet.flatten(frame.props.style) as ViewStyle;
  const first = StyleSheet.flatten(screen.getByTestId("row-a").parent!.props.style) as ViewStyle;
  const below = Number(edge.marginBottom ?? 0) + (filter ? Number(edge.paddingBottom) : 0);
  const gap = below + Number(wrapper?.paddingBottom ?? 0) + headerPadding() + Number(first.marginTop ?? 0);
  expect(gap).toBe(10);
});

it("leaves the space above a group to its heading", async () => {
  await open({ notify: "ask" }, true);
  expect(screen.getByTestId("notify-card")).toBeTruthy();
  expect(screen.getByRole("header", { name: /^vm0/ })).toBeTruthy();
  expect(headerPadding()).toBe(0);
});

it("keeps the space under the plain chips", async () => {
  await open({});
  expect(screen.getByTestId("chips-wrap")).toHaveStyle({ paddingBottom: 4 });
  expect(headerPadding()).toBe(0);
});

it("lets the address action wrap inside the moved notice", async () => {
  await open({ moved: true });
  expect(screen.getByTestId("use-address-work")).toHaveStyle({ flexShrink: 1 });
});
