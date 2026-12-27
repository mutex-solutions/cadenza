import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import { EMPTY_FILTER } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { aThread, aView, fakeClient, fakeShell, fakeSync, inApp, renderInApp } from "../../test/artifact";
import { fakeLibrary, libItem, sourceLib } from "../../test/library";
import { ArtifactBar } from "./ArtifactBar";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));

function setup(view: ThreadView | undefined, sidebar?: { shown: boolean; toggle: () => void; needsYou: number }) {
  const client = fakeClient({
    "thread-status": () => ({}),
    "artifact-unpublish": () => ({ closed: [{ id: "p1", host: "Team" }], closed_links: ["l1"], people: 1 }),
    "artifact-publish": () => ({ pages_off: 1, links_off: 2 }),
    "artifact-access": () => ({ artifact_id: "t1", rule: "follow", hidden: false, grants: [] }),
    machines: () => ({ machines: [] }),
  });
  const shell = fakeShell();
  const props = { onBack: jest.fn(), onReply: jest.fn(), onChanged: jest.fn() };
  return { client, shell, props, ui: <ArtifactBar view={view} sidebar={sidebar} {...props} /> };
}

async function openMenu() {
  await fireEvent.press(screen.getByRole("button", { name: "More" }));
}

describe("ArtifactBar", () => {
  it("names the exported file after the older version on screen", async () => {
    const view = aView();
    view.posts.push({ ...view.posts[0]!, id: "p2", seq: 2, title: "Final draft" });
    const s = setup(view);
    await renderInApp(<ArtifactBar view={view} version={1} {...s.props} />, s);
    await openMenu();
    await fireEvent.press(screen.getByTestId("menu-export"));
    expect(screen.getByText("first-draft.cadenza")).toBeTruthy();
  });

  it("leads from who can see it to the agents that can read it", async () => {
    const s = setup(aView());
    const own = { id: "me", handle: "long", name: "Long", server: "" };
    const client = fakeClient({
      "artifact-access": () => ({ artifact_id: "t1", rule: "follow", hidden: false, grants: [] }),
      machines: () => ({ machines: [] }),
      "share-hosts": () => ({ hosts: [] }),
      "artifact-copies": () => ({ copies: [] }),
      version: () => ({ mode: "public", features: ["several-links", "give", "share"] }),
      people: () => ({ sent_to: [], contacts: [], blocked: [] }),
      sharing: () => ({ role: "owner", owner: own, people: [{ person: own, role: "view", state: "in" }], copies: [], links: [] }),
    });
    await renderInApp(s.ui, { ...s, client });
    await openMenu();
    await fireEvent.press(screen.getByTestId("menu-share"));
    await fireEvent.press(await screen.findByTestId("share-who-row"));
    await fireEvent.press(screen.getByTestId("who-agents"));
    expect(screen.queryByTestId("share-sheet")).toBeNull();
    expect(await screen.findByText("Follow my access level")).toBeTruthy();
  });

  it("goes back to the library on a phone", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Back to the library" }));
    expect(s.props.onBack).toHaveBeenCalledTimes(1);
  });
  it("says Back while there is a step to go back in the pages, and Library when it leaves", async () => {
    const s = setup(aView());
    const bar = (backInPages: boolean) => inApp(<ArtifactBar view={aView()} {...s.props} backInPages={backInPages} />, s);
    const { rerender } = await renderInApp(<ArtifactBar view={aView()} {...s.props} backInPages />, s);
    expect(screen.getByRole("button", { name: "Back to where you were in this artifact" })).toBeTruthy();
    expect(screen.getByText("Back")).toBeTruthy();
    expect(screen.queryByText("Library")).toBeNull();
    await rerender(bar(false));
    expect(screen.getByText("Library")).toBeTruthy();
  });
  it("shows the sidebar toggle with the needs-you count on large screens", async () => {
    const toggle = jest.fn();
    const s = setup(aView(), { shown: false, toggle, needsYou: 2 });
    await renderInApp(s.ui, s);
    expect(screen.queryByRole("button", { name: "Back to the library" })).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Show sidebar, 2 need you" }));
    expect(toggle).toHaveBeenCalledTimes(1);
  });
  it("⋯ opens the menu titled with the artifact; Reply calls onReply and has no dead block-comment control", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    expect(screen.queryByText("Login redesign")).toBeNull();
    await openMenu();
    expect(screen.getByText("Login redesign")).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: "Comment on a block" })).toBeNull();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Reply" }));
    expect(s.props.onReply).toHaveBeenCalledTimes(1);
    expect(screen.queryByText("Login redesign")).toBeNull();
  });
  it.each(["decision", "options"])("has no Share for a %s question", async (template) => {
    const question = { id: "p1", seq: 1, title: "Retry or quarantine?", attachments: [{ index: 0, template }], created_at: 0 };
    const s = setup(aView({ posts: [question] as ThreadView["posts"] }));
    await renderInApp(s.ui, s);
    await openMenu();
    expect(screen.queryByTestId("menu-share")).toBeNull();
    expect(screen.getByText("Nothing to share yet")).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Agent access" })).toBeTruthy();
  });
  it("needs a connection to archive the open artifact", async () => {
    const s = setup(aView());
    const sync = fakeSync();
    sync.getState().connection = "offline";
    await renderInApp(s.ui, { ...s, sync });
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Archive" }));
    expect(s.shell.toast).toHaveBeenCalledWith("You need a connection to do that.");
    expect(s.client.call).not.toHaveBeenCalledWith("thread-status", expect.anything());
  });
  it("Archive sets the status, refreshes and offers Restore as undo", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Archive" }));
    expect(s.client.call).toHaveBeenCalledWith("thread-status", { params: { id: "t1" }, body: { status: "archived" } });
    expect(s.props.onChanged).toHaveBeenCalledTimes(1);
    const [msg, undo] = s.shell.toast.mock.calls[0]!;
    expect(msg).toBe("Archived");
    const { library } = s.shell.sources;
    expect(library.removed).toHaveBeenCalledWith("src1", "t1");
    expect(library.returned).not.toHaveBeenCalled();
    undo?.();
    await waitFor(() => expect(library.returned).toHaveBeenCalledWith("src1", "t1"));
    expect(s.shell.toast).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("thread-status", { params: { id: "t1" }, body: { status: "active" } }));
  });
  it("an archived artifact offers Restore", async () => {
    const s = setup(aView({ thread: aThread({ status: "archived" }) }));
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Restore" }));
    expect(s.client.call).toHaveBeenCalledWith("thread-status", { params: { id: "t1" }, body: { status: "active" } });
    expect(s.shell.toast.mock.calls[0]![0]).toBe("Restored");
  });
  it("Restore takes it out of the Archived list", async () => {
    const s = setup(aView({ thread: aThread({ status: "archived" }) }));
    const library = fakeLibrary({ filter: { ...EMPTY_FILTER, also: ["archived"] } });
    s.shell.sources = { ...s.shell.sources, library } as never;
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Restore" }));
    await waitFor(() => expect(library.removed).toHaveBeenCalledWith("src1", "t1"));
    expect(library.returned).not.toHaveBeenCalled();
  });
  it("Star stars it in the library", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Star, Keep it at the top" }));
    expect(s.shell.sources.library.star).toHaveBeenCalledWith("src1", "t1", true);
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Starred"));
  });
  it("Star says so when the server refuses", async () => {
    const s = setup(aView());
    jest.mocked(s.shell.sources.library.star).mockResolvedValueOnce({ failed: new PlainError("Broken") });
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Star, Keep it at the top" }));
    await waitFor(() => expect(s.shell.toast.mock.calls).toEqual([["Couldn't change the star. Try again."]]));
  });
  it.each(["loaded", "further down"])("Unstar takes the star off a starred one (its row is %s)", async (where) => {
    const s = setup(aView());
    const row = libItem("t1", { starred: true });
    const lib = where === "loaded" ? sourceLib("src1", [row]) : { ...sourceLib("src1", []), starred: [row] };
    const library = fakeLibrary({ libs: [lib] });
    s.shell.sources = { ...s.shell.sources, library } as never;
    await renderInApp(s.ui, s);
    await openMenu();
    expect(screen.queryByRole("menuitem", { name: /^Star/ })).toBeNull();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Unstar, Remove from Starred" }));
    expect(library.star).toHaveBeenCalledWith("src1", "t1", false);
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Unstarred"));
  });
  it("Copy id copies the cadenza open command", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Copy id for agents, cadenza open t1" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith("cadenza open t1");
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Copied"));
  });
  it("Agent access opens the access sheet for the artifact", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Agent access" }));
    expect(await screen.findByRole("radio", { name: /^Follow my access level/ })).toBeTruthy();
    expect(s.client.call).toHaveBeenCalledWith("artifact-access", { params: { id: "t1" } });
  });
  it("shows a failed status change", async () => {
    const s = setup(aView());
    s.client.call.mockRejectedValueOnce(new PlainError("Offline"));
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Archive" }));
    expect(s.shell.toast).toHaveBeenCalledWith("Offline.");
    expect(s.props.onChanged).not.toHaveBeenCalled();
  });
  it("has no Unpublish on an agent's artifact", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await openMenu();
    expect(screen.queryByTestId("menu-unpublish")).toBeNull();
  });
  it("Unpublish takes back your own artifact, refreshes and offers Undo", async () => {
    const s = setup(aView({ thread: aThread({ kind: "upload" }) }));
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(
      screen.getByRole("menuitem", { name: "Unpublish, Hides it from agents and turns off public pages and share links" }),
    );
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalled());
    expect(s.client.call).toHaveBeenCalledWith("artifact-unpublish", { params: { id: "t1" }, body: {} });
    expect(s.props.onChanged).toHaveBeenCalledTimes(1);
    const [msg, undo] = s.shell.toast.mock.calls[0]!;
    expect(msg).toBe("Unpublished. Its public page on Team is off. 1 share link is off. 1 person still has access.");
    undo?.();
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("artifact-publish", { params: { id: "t1" }, body: { open: ["p1", "l1"] } }),
    );
    await waitFor(() => expect(s.props.onChanged).toHaveBeenCalledTimes(2));
  });
  it("an unpublished canvas offers Publish again", async () => {
    const s = setup(aView({ thread: aThread({ kind: "canvas", unpublished: true }) }));
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(
      screen.getByRole("menuitem", { name: "Publish again, Agents can read it again. Public pages and share links stay off" }),
    );
    await waitFor(() => expect(s.shell.toast.mock.calls[0]?.[0]).toMatch(/1 public page and 2 share links are still off/));
    expect(s.client.call).toHaveBeenCalledWith("artifact-publish", { params: { id: "t1" }, body: {} });
  });
  it("shows a failed Unpublish and looks again: agents may be out already", async () => {
    const s = setup(aView({ thread: aThread({ kind: "upload" }) }));
    await renderInApp(s.ui, s);
    await openMenu();
    s.client.call.mockRejectedValueOnce(new PlainError("Offline"));
    await fireEvent.press(screen.getByTestId("menu-unpublish"));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Offline."));
    expect(s.props.onChanged).toHaveBeenCalledTimes(1);
  });
  it("has no Save a copy with only this source: there is nowhere else to save it", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await openMenu();
    expect(screen.queryByTestId("menu-save-copy")).toBeNull();
    expect(screen.getByTestId("menu-export")).toBeTruthy();
  });
  it("offers Save a copy when another source is signed in, and not for one that is signed out", async () => {
    const list = [
      { id: "src1", name: "Home", url: "http://home.test", addedAt: 0 },
      { id: "other", name: "Studio", url: "http://studio.test", addedAt: 1 },
    ];
    const withOther = (signedIn: boolean) => {
      const s = setup(aView());
      const sources = { ...s.shell.sources, list, conns: { src1: { signedIn: true }, other: { signedIn, client: s.client } } };
      return { ...s, shell: fakeShell({ sources: sources as never }) };
    };
    const out = withOther(false);
    const first = await renderInApp(out.ui, out);
    await openMenu();
    expect(screen.queryByTestId("menu-save-copy")).toBeNull();
    await first.unmount();
    const s = withOther(true);
    await renderInApp(s.ui, s);
    await openMenu();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Save a copy, A frozen copy you own, on another source" }));
    expect(await screen.findByText("A frozen copy you own on Studio. It won't follow changes to the original.")).toBeTruthy();
  });
  it("keeps the menu shut until the artifact has loaded", async () => {
    const s = setup(undefined);
    await renderInApp(s.ui, s);
    await openMenu();
    expect(screen.queryByRole("menuitem", { name: "Archive" })).toBeNull();
  });

  it("shares the version Share was opened on, with its own count of pages, also when a new one arrives meanwhile", async () => {
    const paged = (seq: number, n: number) => {
      const pages = Array.from({ length: n }, (_, i) => ({ id: `p${i}`, title: "", slots: [] }));
      return { id: `v${seq}`, seq, title: "", attachments: [{ index: 0, data: { slots: [], pages } }], created_at: 0 };
    };
    const s = setup(undefined);
    const client = fakeClient({
      "share-hosts": () => ({ hosts: [{ id: "h1", name: "Mutex", url: "https://c.example", publishes: true, copies: [], created_at: 0 }] }),
      "artifact-copies": () => ({ copies: [] }),
      version: () => ({ mode: "local" }),
      "copy-publish": () => ({}),
    });
    const bar = (posts: object[]) => <ArtifactBar view={aView({ posts } as Partial<ThreadView>)} version={1} {...s.props} />;
    const { rerender } = await renderInApp(bar([paged(1, 2)]), { ...s, client });
    await openMenu();
    await fireEvent.press(screen.getByTestId("menu-share"));
    await rerender(inApp(bar([paged(1, 2), paged(2, 9)]), { ...s, client }));
    expect(screen.getByText("All 2 pages are shared, including collapsed parts.")).toBeTruthy();
    expect(screen.getByText("Version 1 of 2")).toBeTruthy();
    await fireEvent.press(await screen.findByRole("button", { name: /^Publish on Mutex/ }));
    await waitFor(() =>
      expect(client.call).toHaveBeenCalledWith("copy-publish", {
        params: { id: "t1" },
        body: { host_id: "h1", version: 1, sync: false },
      }),
    );
  });
});
