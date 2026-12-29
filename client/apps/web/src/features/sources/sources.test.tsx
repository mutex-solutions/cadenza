import { useEffect } from "react";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { RECENT_KEY, artifactOpened, connectionLine, parseRecent, serializeRecent } from "@cadenza/app-state";
import LibraryPage from "../library/LibraryPage.tsx";
import { Sidebar } from "../library/Sidebar.tsx";
import { libItem, libPage, makeServices, press, renderWith, thread, threadView } from "../../app/test/helpers.tsx";
import "../../app/test/screens.ts";
import { ServicesProvider, useServices } from "../../app/services.tsx";
import { SourceServices } from "./SourceServices.tsx";
import { App } from "../../app/App.tsx";
import { requestUpload } from "../artifact/upload/uploadRequests.ts";
import SourceArtifact from "./SourceArtifact.tsx";
import { SourcesSettings } from "./SourcesSettings.tsx";
import { AddSourceDialog } from "./AddSourceDialog.tsx";
import { navigate, renameHere } from "../../app/router.tsx";
import { foldedPref, groupByPref, welcomePref } from "../../app/prefs.ts";
import { made } from "../artifact/note/test/fakeEditor.ts";

vi.mock("../artifact/note/loadEditor.ts", () => ({ loadEditor: () => import("../artifact/note/test/fakeEditor.ts") }));

const routes = {
  "GET /api/v1/library": () => libPage([libItem("t1", { title: "Checkout redesign", needs_you: true, open_questions: 1 })]),
  "GET /api/v1/shared": () => ({ body: { items: [] } }),
  "GET /api/v1/version": () => ({ body: { mode: "public", web_sources: false } }),
  "POST /api/v1/auth/app/token": () => ({ body: { access_token: "acc", refresh_token: "ref2", expires: 9e12 } }),
  "POST /api/v1/auth/logout": () => ({ body: {} }),
};

/** One other source, signed in on this device (its refresh token kept). */
function withWork() {
  localStorage.setItem("cadenza.sources", JSON.stringify([{ id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 }]));
  localStorage.setItem("cadenza.source-token.work.example", "ref1");
}

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  history.replaceState(null, "", "/");
});

describe("several sources in the library", () => {
  it("only matches a saved opening to the row from that source", async () => {
    withWork();
    const opened = artifactOpened({ source: "work.example", origin: "https://work.example", where: "Work", id: "t1", title: "Checkout" });
    localStorage.setItem(RECENT_KEY, serializeRecent([{ ...opened, openedAt: 1 }]));
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([libItem("t1", { title: "Checkout", unread: true })]),
    });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const work = await screen.findByRole("region", { name: "Work" });
    const home = await screen.findByRole("region", { name: "Home" });
    const row = await within(work).findByRole("link", { name: /^Checkout/ });
    expect(row.getAttribute("aria-label")).toMatch(/, updated since you opened it$/);
    expect(
      within(home)
        .getByRole("link", { name: /^Checkout/ })
        .getAttribute("aria-label"),
    ).toMatch(/, new$/);
    services.sources.stop();
  });

  it("shows a band per source, their list and rows that open on their own source", async () => {
    withWork();
    const { services, f } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const nav = await screen.findByRole("navigation", { name: "Sources" });
    expect(within(nav).getByRole("button", { name: /All sources/ })).toBeTruthy();
    expect(within(nav).getByRole("button", { name: /^Work/ })).toBeTruthy();
    const work = await screen.findByRole("region", { name: "Work" });
    await waitFor(() =>
      expect(
        within(work)
          .getByRole("link", { name: /^Checkout redesign/ })
          .getAttribute("href"),
      ).toBe("/sources/work.example/a/t1"),
    );
    expect(within(work).getByText(/work\.example · Public · 1 needs you/)).toBeTruthy();
    const home = screen.getByRole("region", { name: "Home" });
    expect(
      within(home)
        .getByRole("link", { name: /^Checkout redesign/ })
        .getAttribute("href"),
    ).toBe("/a/t1");
    // the other source got its own token, and only over its own origin
    const toWork = f.calls.filter((c) => c.url.startsWith("https://work.example/api/v1/library"));
    expect(toWork.length).toBeGreaterThan(0);
    expect(
      f.calls.filter((c) => !c.url.startsWith("https://work.example")).every((c) => !new Headers(c.headers).get("Authorization")),
    ).toBe(true);
    // the Needs you chip counts every source shown
    await waitFor(() => expect(screen.getByRole("button", { name: "Needs you, 2" })).toBeTruthy());
    fireEvent.click(within(nav).getByRole("button", { name: /^Work/ }));
    expect(screen.queryByRole("region", { name: "Home" })).toBeNull();
    expect(screen.getByRole("button", { name: "Needs you, 1" })).toBeTruthy();
    services.sources.stop();
  });

  it("says that a server is gone as soon as it doesn't answer, and online once it does", async () => {
    withWork();
    let gone: string[] = [];
    const down = (at: string, body: unknown) => () => {
      if (gone.includes(at)) throw new TypeError("Failed to fetch");
      return { body };
    };
    const events = { events: [], last: 1 };
    const { services, f } = makeServices({
      ...routes,
      "GET /api/v1/events": down("home", events),
      "GET https://work.example/api/v1/events": down("work", events),
      "GET https://work.example/api/v1/threads/t1": down("work", threadView("t1")),
    });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const work = await screen.findByRole("region", { name: "Work" });
    const home = await screen.findByRole("region", { name: "Home" });
    await within(work).findByText("Online");
    const lists = () => f.calls.filter((c) => c.url.includes("/library")).length;
    // Once connected, the list there is asked for a last time, a moment later: that one is not what this counts.
    await waitFor(() => expect(lists()).toBe(4));
    const asked = lists();
    const sync = () => services.sources.scope("work.example")?.sync;
    gone = ["work"];
    // Opening something there is enough to know.
    await act(
      async () =>
        void (await sync()
          ?.refreshThread("t1")
          .catch(() => undefined)),
    );
    expect(within(work).queryByText("Online")).toBeNull();
    expect(within(work).getByText(/can't reach it · last updated/)).toBeTruthy();
    expect(within(home).getByText("Online")).toBeTruthy();
    expect(within(work).getByRole("link", { name: /^Checkout redesign/ })).toBeTruthy();
    expect(lists()).toBe(asked);
    gone = [];
    fireEvent.click(within(work).getByRole("button", { name: "Try again: Work" }));
    await within(work).findByText("Online");
    // The next look for changes finds it out too, also of this server.
    gone = ["work", "home"];
    await act(() => services.sync.start());
    act(() => {
      sync()?.reconnect();
      services.sync.reconnect();
    });
    await waitFor(() => expect(screen.queryByText("Online")).toBeNull());
    gone = [];
    fireEvent.click(within(home).getByRole("button", { name: "Try again: Home" }));
    await within(home).findByText("Online");
    services.sources.stop();
    services.sync.stop();
  });

  it("says in Settings too that this server is gone", async () => {
    let gone = false;
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/events": () => {
        if (gone) throw new TypeError("Failed to fetch");
        return { body: { events: [], last: 1 } };
      },
    });
    act(() => services.sources.setEnabled(true, "local"));
    await act(() => services.library.reload());
    renderWith(<SourcesSettings />, services);
    const home = await screen.findByRole("button", { name: /this computer/ });
    expect(home.textContent).not.toContain("Can't reach it");
    gone = true;
    await act(() => services.sync.start());
    act(() => services.sync.reconnect());
    await waitFor(() => expect(services.sync.getState().connection).toBe("offline"));
    expect(home.textContent).toContain("Can't reach it");
    services.sync.stop();
  });

  it("keeps a source folded after a reload, apart from the others", async () => {
    withWork();
    const { services } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    const page = renderWith(<LibraryPage />, services);
    const work = () => screen.findByRole("region", { name: "Work" });
    await within(await work()).findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.click(within(await work()).getByRole("button", { name: "Work" }));
    expect(localStorage.getItem("cadenza.folded")).toBe('["source:work.example"]');
    page.unmount();
    renderWith(<LibraryPage />, services);
    const heading = within(await work()).getByRole("button", { name: "Work" });
    expect(heading.getAttribute("aria-expanded")).toBe("false");
    expect(within(await work()).queryByRole("link")).toBeNull();
    expect(within(screen.getByRole("region", { name: "Home" })).getByRole("link", { name: /^Checkout redesign/ })).toBeTruthy();
    fireEvent.click(heading);
    expect(localStorage.getItem("cadenza.folded")).toBe("[]");
    services.sources.stop();
  });

  it("folds a group in one source only, and keeps what an earlier version folded", async () => {
    withWork();
    foldedPref.set("source:gone.example,m:old");
    groupByPref.set("client");
    onTestFinished(() => groupByPref.set("date"));
    const { services } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const work = await screen.findByRole("region", { name: "Work" });
    await within(work).findByRole("link", { name: /^Checkout redesign/ });
    const group = work.querySelector<HTMLElement>("button.fold")!;
    fireEvent.click(group);
    await waitFor(() => expect(within(work).queryByRole("link")).toBeNull());
    expect(within(screen.getByRole("region", { name: "Home" })).getByRole("link", { name: /^Checkout redesign/ })).toBeTruthy();
    expect(JSON.parse(foldedPref.get())).toEqual(["source:gone.example", "m:old", "source:work.example/m:m1"]);
    foldedPref.set("");
    services.sources.stop();
  });

  it("has one New button over the sources shown, and one source alone folds nothing", async () => {
    withWork();
    const rows = { home: [libItem("h1")], work: [libItem("w1")] };
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": (c) => libPage(c.url.startsWith("https://work.example") ? rows.work : rows.home),
    });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const work = await screen.findByRole("region", { name: "Work" });
    await within(work).findByRole("link", { name: /^Artifact w1/ });
    const NOW = Date.now();
    rows.home = [libItem("h2", { updated_at: NOW - 1 }), libItem("h1")];
    rows.work = [...Array.from({ length: 6 }, (_, i) => libItem(`n${i}`, { updated_at: NOW - i })), libItem("w1")];
    await act(async () => {
      await Promise.all([services.library.reload(), services.sources.scope("work.example")?.library.reload()]);
    });
    fireEvent.click(await screen.findByRole("button", { name: /^7 new (or changed )?artifacts\. Show them\.$/ }));
    await waitFor(() => expect(document.activeElement?.getAttribute("data-row")).toBe("n0"));
    expect(screen.getByRole("link", { name: /^Artifact h2/ })).toBeTruthy();
    expect(within(work).getAllByRole("link")).toHaveLength(5);
    fireEvent.click(within(screen.getByRole("navigation", { name: "Sources" })).getByRole("button", { name: /^Work/ }));
    await waitFor(() => expect(within(screen.getByRole("region", { name: "Work" })).getAllByRole("link")).toHaveLength(7));
    services.sources.stop();
  });

  it("shows the open artifact, and the one Show goes to, in a source you folded", async () => {
    withWork();
    const work = [libItem("w1"), libItem("w2")];
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": (c) => libPage(c.url.startsWith("https://work.example") ? work : [libItem("h1")]),
    });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<Sidebar currentId="w1" currentSource="work.example" />, services);
    const band = await screen.findByRole("region", { name: "Work" });
    await within(band).findByRole("link", { name: /^Artifact w1/ });
    fireEvent.click(within(band).getByRole("button", { name: "Work" }));
    const shown = () => within(band).queryAllByRole("link");
    expect(shown().map((l) => l.dataset.row)).toEqual(["w1"]);
    work.unshift(libItem("w9", { updated_at: Date.now() }));
    await act(async () => services.sources.scope("work.example")?.library.reload());
    fireEvent.click(await screen.findByRole("button", { name: /^1 new (or changed )?artifact\. Show it\.$/ }));
    await waitFor(() => expect(document.activeElement?.getAttribute("data-row")).toBe("w9"));
    expect(shown().map((l) => l.dataset.row)).toEqual(["w1", "w9"]);
    foldedPref.set("");
    services.sources.stop();
  });

  it("passes a source's own changes to what its screens show", async () => {
    withWork();
    const { services } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    const scope = services.sources.scope("work.example")!;
    const told: string[] = [];
    let tell: Parameters<typeof scope.sync.onChange>[0] = () => undefined;
    scope.sync.onChange = (f) => {
      tell = f;
      return () => undefined;
    };
    function Listener() {
      const { onChange } = useServices();
      useEffect(() => onChange((e) => told.push(e?.kind ?? "missed")), [onChange]);
      return null;
    }
    renderWith(
      <SourceServices scope={scope}>
        <Listener />
      </SourceServices>,
      services,
    );
    tell({ seq: 1, at: 1, kind: "access.changed" });
    tell();
    expect(told).toEqual(["access.changed", "missed"]);
    services.sources.stop();
  });

  it("says there is no page for a source you don't have, as the page's heading", async () => {
    history.replaceState(null, "", "/sources/gone.example/a/t1");
    const { services } = makeServices(routes);
    renderWith(<SourceArtifact params={{ source: "gone.example", id: "t1" }} />, services);
    expect(screen.getByRole("heading", { level: 1, name: "There's no page at /sources/gone.example/a/t1." })).toBeTruthy();
  });

  it("names the source in an artifact's path and in Who can read, and shows only that source from the path", async () => {
    withWork();
    history.replaceState(null, "", "/sources/work.example/a/t1");
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/threads/t1": () => ({ body: threadView("t1", { thread: thread("t1", { title: "Nightly", machine: "build-1" }) }) }),
      "POST /api/v1/threads/t1/read": () => ({ body: {} }),
      "GET /api/v1/artifacts/t1/access": () => ({ body: { artifact_id: "t1", rule: "follow", hidden: false, grants: [] } }),
      "GET /api/v1/access": () => ({ body: { level: 2 } }),
      "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
      "GET /api/v1/machines": () => ({ body: { machines: [] } }),
      "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
    });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
      services.sources.full.rename("work.example", "Acme");
    });
    renderWith(<SourceArtifact params={{ source: "work.example", id: "t1" }} />, services);
    const path = await screen.findByRole("navigation", { name: "Where this is" });
    await waitFor(() => expect(path.textContent).toContain("Acme›build-1›shop-web›Nightly"));
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: /Agent access/ }));
    const who = await screen.findByRole("dialog", { name: "Agent access" });
    expect(within(who).getByText("Agents on Acme")).toBeTruthy();
    fireEvent.click(within(who).getByRole("button", { name: "Close" }));
    fireEvent.click(within(path).getByRole("button", { name: "Acme" }));
    expect(services.sources.getState().only).toBe("work.example");
    expect(location.pathname).toBe("/");
    services.sources.stop();
  });

  it("saves an upload and a new canvas on this server, without asking, also while another source is on screen", async () => {
    withWork();
    history.replaceState(null, "", "/sources/work.example/a/t1");
    const { services, f } = makeServices({
      ...routes,
      "GET /api/v1/version": () => ({ body: { mode: "public", web_sources: true } }),
      "GET /api/v1/me": () => ({ body: { owner_id: "o" } }),
      "GET /api/v1/machines": () => ({ body: { machines: [] } }),
      "GET /api/v1/drafts": () => ({ body: { drafts: [], revisions: true } }),
      "POST /api/v1/drafts": () => ({ body: { id: "d_1", updated_at: 1, revision: 1 } }),
      "POST /api/v1/uploads": () => ({ body: { uploads: [], existing: [] } }),
      "POST /api/v1/artifacts/uploads": () => ({ body: { artifact_id: "t_9", post_id: "p", version: 1 } }),
    });
    renderWith(<App />, services);
    await waitFor(() => expect(f.calls.some((c) => c.url.startsWith("https://work.example/api/v1/threads/t1"))).toBe(true));
    act(() => requestUpload([new File(["a"], "plan.pdf", { type: "application/pdf" })]));
    const dialog = await screen.findByRole("dialog", { name: "Upload 1 file" });
    // The only question is who can read it.
    expect(within(dialog).getAllByRole("radiogroup")).toHaveLength(1);
    expect(within(dialog).queryByText("Work")).toBeNull();
    fireEvent.click(within(dialog).getByRole("button", { name: "Done" }));
    await waitFor(() => expect(location.pathname).toBe("/a/t_9"));
    act(() => navigate("/new"));
    const before = made.length;
    await waitFor(() => expect(made.length).toBe(before + 1));
    act(() => made.at(-1)?.type("Plan"));
    await waitFor(() => expect(f.calls.some((c) => c.method === "POST" && c.url.endsWith("/api/v1/drafts"))).toBe(true), { timeout: 3000 });
    const sent = f.calls.filter((c) => c.method === "POST" && /\/(uploads|drafts)$/.test(c.url));
    expect(sent.length).toBeGreaterThanOrEqual(3);
    expect(sent.filter((c) => c.url.startsWith("https://work.example"))).toEqual([]);
    services.sources.stop();
  });

  it("keeps the editor when its canvas gets another address: it was deleted there and goes on as a new one", async () => {
    withWork();
    history.replaceState(null, "", "/sources/work.example/a/t1/edit");
    const { services } = makeServices({ ...routes, "GET /api/v1/version": () => ({ body: { server: "0.3.4", features: ["editing"] } }) });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    const view = renderWith(<SourceArtifact params={{ source: "work.example", id: "t1" }} />, services);
    await waitFor(() => expect(document.querySelector(".cz-editor")).toBeTruthy());
    const editor = document.querySelector<HTMLElement>(".cz-editor");
    act(() => renameHere("/sources/work.example/new/d_1"));
    view.rerender(
      <ServicesProvider value={services}>
        <SourceArtifact params={{ source: "work.example", id: "t1" }} />
      </ServicesProvider>,
    );
    // Another screen that loads would hide it first.
    expect(document.querySelector(".cz-editor")).toBe(editor);
    expect(editor?.style.display).not.toBe("none");
    services.sources.stop();
  });

  it("shows a signed-out source with Sign in, and nothing else of it", async () => {
    withWork();
    localStorage.removeItem("cadenza.source-token.work.example");
    const { services } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const work = await screen.findByRole("region", { name: "Work" });
    expect(within(work).getByText("work.example · Signed out")).toBeTruthy();
    expect(within(work).getByRole("button", { name: "Sign in" })).toBeTruthy();
    expect(within(work).queryByRole("link")).toBeNull();
  });

  it("with web_sources off: one library, no source list, no Add server, no tokens kept", async () => {
    withWork();
    const { services } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(false);
      services.sources.start();
    });
    renderWith(
      <>
        <LibraryPage />
        <SourcesSettings />
      </>,
      services,
    );
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    expect(screen.queryByRole("navigation", { name: "Sources" })).toBeNull();
    expect(screen.queryByRole("region", { name: "Work" })).toBeNull();
    expect(screen.queryByText("Add server")).toBeNull();
    expect(screen.queryByText("Other servers")).toBeNull();
    expect(localStorage.getItem("cadenza.source-token.work.example")).toBeNull();
  });

  it("signs out of and removes a source from Settings, and drops its rows from Recently viewed", async () => {
    withWork();
    const at = (source: string, origin: string) => ({
      ...artifactOpened({ source, origin, where: source, id: "t1", title: source || "home" }),
      openedAt: 1,
    });
    localStorage.setItem(RECENT_KEY, serializeRecent([at("work.example", "https://work.example"), at("", location.origin)]));
    const { services } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<SourcesSettings />, services);
    fireEvent.click(await screen.findByRole("button", { name: /^Work/ }));
    const signIn = vi.spyOn(services.sources.full, "signIn").mockResolvedValue();
    press(await screen.findByRole("button", { name: "Sign out" }));
    // The button stays and becomes this one: the second click of a double click isn't for it.
    press(await screen.findByRole("button", { name: "Sign in again" }), 2);
    expect(signIn).not.toHaveBeenCalled();
    expect(localStorage.getItem("cadenza.source-token.work.example")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Remove from this device" }));
    fireEvent.click(await screen.findByRole("button", { name: "Remove" }));
    await waitFor(() => expect(JSON.parse(localStorage.getItem("cadenza.sources") ?? "[]")).toEqual([]));
    await waitFor(() => expect(parseRecent(localStorage.getItem(RECENT_KEY)).map((e) => e.title)).toEqual(["home"]));
  });
});

it("says what was not sent before leaving a source deletes it, and lets the person stay", async () => {
  withWork();
  const answer = "cadenza.unsent/work.example/answer/q_1";
  localStorage.setItem(answer, JSON.stringify({ note: "Monday" }));
  // Nothing of this one goes.
  localStorage.setItem("cadenza.unsent/home/answer/q_2", JSON.stringify({ note: "Tuesday" }));
  const { services } = makeServices(routes);
  act(() => {
    services.sources.setEnabled(true, "local");
    services.sources.start();
  });
  renderWith(<SourcesSettings />, services);
  fireEvent.click(await screen.findByRole("button", { name: /^Work/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Remove from this device" }));
  expect(screen.getByText(/Not sent yet: 1 answer\. Removing it deletes it from this browser\.$/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
  expect(screen.getByRole("dialog", { name: "Sign out of Work?" }).textContent).toContain("Not sent yet: 1 answer. Signing out deletes it");
  fireEvent.click(screen.getByRole("button", { name: "Stay signed in" }));
  expect(localStorage.getItem(answer)).not.toBeNull();
  fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
  fireEvent.click(screen.getByRole("button", { name: "Delete and sign out" }));
  await screen.findByRole("button", { name: "Sign in again" });
  expect(localStorage.getItem(answer)).toBeNull();
  localStorage.removeItem("cadenza.unsent/home/answer/q_2");
});

it("does not remove a source with an answer written in another tab after the question opened", async () => {
  withWork();
  const { services } = makeServices(routes);
  act(() => {
    services.sources.setEnabled(true, "local");
    services.sources.start();
  });
  renderWith(<SourcesSettings />, services);
  fireEvent.click(await screen.findByRole("button", { name: /^Work/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Remove from this device" }));
  expect(screen.queryByText(/Not sent yet/)).toBeNull();
  const answer = "cadenza.unsent/work.example/answer/q_1";
  localStorage.setItem(answer, JSON.stringify({ note: "Monday" }));
  const remove = () => act(async () => void fireEvent.click(screen.getByRole("button", { name: "Remove" })));
  await remove();
  expect(localStorage.getItem(answer)).not.toBeNull();
  expect(screen.getByText(/Not sent yet: 1 answer\. Removing it deletes it from this browser\.$/)).toBeTruthy();
  await remove();
  await waitFor(() => expect(JSON.parse(localStorage.getItem("cadenza.sources") ?? "[]")).toEqual([]));
  expect(localStorage.getItem(answer)).toBeNull();
});

describe("a page opened by plain http on the network", () => {
  const LAN = { origin: "http://192.168.1.20:8080" };
  const said =
    /A page opened by plain http:\/\/ can't sign in to another source\. Open Cadenza by its https:\/\/ address, or at http:\/\/localhost/;

  it("says on a signed-out source's band why it can't sign in, in place of the button", async () => {
    withWork();
    localStorage.removeItem("cadenza.source-token.work.example");
    const { services } = makeServices(routes, LAN);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const work = await screen.findByRole("region", { name: "Work" });
    expect(within(work).getByText(said)).toBeTruthy();
    expect(within(work).queryByRole("button", { name: "Sign in" })).toBeNull();
  });

  it("says in Add server what to do, before any address is typed", () => {
    const { services } = makeServices(routes, LAN);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.setAdding(true);
    });
    renderWith(<AddSourceDialog />, services);
    const dialog = screen.getByRole("dialog", { name: "Add server" });
    expect(within(dialog).getByRole("alert").textContent).toMatch(said);
    expect(within(dialog).queryByLabelText("Address")).toBeNull();
    fireEvent.click(within(dialog).getByRole("button", { name: "OK" }));
    expect(services.sources.getState().adding).toBe(false);
  });
});

describe("Add server", () => {
  it("opens with the address it was asked to add", () => {
    const { services } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.setAdding(true, "work.example");
    });
    renderWith(<AddSourceDialog />, services);
    expect(screen.getByLabelText<HTMLInputElement>("Address").value).toBe("work.example");
  });

  it("says plainly when the address isn't a Cadenza server, and stays on this page", async () => {
    const { services } = makeServices({
      ...routes,
      "GET https://hello/api/v1/version": () => {
        throw new TypeError("Failed to fetch");
      },
    });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.setAdding(true);
    });
    renderWith(<AddSourceDialog />, services);
    const dialog = screen.getByRole("dialog", { name: "Add server" });
    fireEvent.change(within(dialog).getByLabelText("Address"), { target: { value: "hello" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Continue" }));
    expect(await within(dialog).findByText("Can't reach hello. Check the address and that the server is running.")).toBeTruthy();
    expect(services.sources.getState().sources.map((v) => v.source.id)).not.toContain("hello");
    expect(location.pathname).toBe("/");
  });

  /** Opens the dialog and checks an address; the source there answers with its mode. */
  async function found(mode: string, homeMode = "local") {
    const { services } = makeServices({ ...routes, "GET https://work.example/api/v1/version": () => ({ body: { api: 1, mode } }) });
    act(() => {
      services.sources.setEnabled(true, homeMode);
      services.sources.setAccount("o_1");
      services.sources.setAdding(true);
    });
    const signIn = vi.spyOn(services.sources.full, "signIn").mockResolvedValue();
    renderWith(<AddSourceDialog />, services);
    const dialog = screen.getByRole("dialog", { name: "Add server" });
    fireEvent.change(within(dialog).getByLabelText("Address"), { target: { value: "work.example" } });
    press(within(dialog).getByRole("button", { name: "Continue" }));
    await within(dialog).findByText(/work\.example is a .* source\. You sign in there next\./);
    return { services, signIn, dialog };
  }
  const also = () => JSON.parse(sessionStorage.getItem("cadenza.source-also") ?? "null") as unknown;

  it("shows what it found after a double click on Continue, and adds nothing", async () => {
    const { signIn, dialog } = await found("public");
    // `found` pressed Continue; this is the second click of a double click there.
    const add = within(dialog).getByRole("button", { name: "Add and sign in" });
    press(add, 2);
    expect(signIn).not.toHaveBeenCalled();
    fireEvent.click(add);
    expect(signIn).toHaveBeenCalledTimes(1);
  });

  it("offers, in the same step, to sync settings through a Public source and publish public links there", async () => {
    const { services, signIn, dialog } = await found("public");
    expect(dialog.textContent).toContain("work.example is a Public source.");
    expect(dialog.textContent).toContain(connectionLine("Home"));
    const sync = within(dialog).getByRole("switch", { name: "Settings sync" });
    const links = within(dialog).getByRole("switch", { name: "Publish there" });
    expect([sync, links].map((sw) => sw.getAttribute("aria-checked"))).toEqual(["false", "false"]);
    expect(dialog.textContent).toMatch(/Sign-ins never sync\./);
    fireEvent.click(sync);
    fireEvent.click(links);
    fireEvent.click(within(dialog).getByRole("button", { name: "Add and sign in" }));
    expect(services.sources.getState().sources.map((v) => v.source.id)).toEqual(["work.example"]);
    expect(signIn).toHaveBeenCalledWith("work.example");
    expect(also()).toEqual({ id: "work.example", sync: true, publish: true });
  });

  it("offers settings sync only, for a source that isn't Public, and keeps nothing when neither is chosen", async () => {
    sessionStorage.setItem("cadenza.source-also", JSON.stringify({ id: "old.example", sync: true, publish: true }));
    const { signIn, dialog } = await found("local");
    expect(within(dialog).getByRole("switch", { name: "Settings sync" })).toBeTruthy();
    expect(within(dialog).queryByRole("switch", { name: "Publish there" })).toBeNull();
    fireEvent.click(within(dialog).getByRole("button", { name: "Add and sign in" }));
    expect(signIn).toHaveBeenCalledWith("work.example");
    expect(also()).toBeNull();
  });

  it("offers no public links elsewhere when this server is Public and holds them itself", async () => {
    const { dialog } = await found("public", "public");
    expect(within(dialog).getByRole("switch", { name: "Settings sync" })).toBeTruthy();
    expect(within(dialog).queryByRole("switch", { name: "Publish there" })).toBeNull();
  });

  it("goes back to change the address without adding anything", async () => {
    const { services, signIn, dialog } = await found("public");
    fireEvent.click(within(dialog).getByRole("button", { name: "Change the address" }));
    expect(within(screen.getByRole("dialog", { name: "Add server" })).getByLabelText<HTMLInputElement>("Address").value).toBe(
      "work.example",
    );
    expect(services.sources.getState().sources).toHaveLength(0);
    expect(signIn).not.toHaveBeenCalled();
  });
});

describe("Welcome to Cadenza", () => {
  it("shows once on a fresh web app that can add servers, adds another source, and comes back from Settings", async () => {
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([]) });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(
      <>
        <LibraryPage />
        <SourcesSettings />
      </>,
      services,
    );
    const welcome = await screen.findByRole("dialog", { name: "Welcome to Cadenza" });
    expect(within(welcome).queryByText(/Connect your server/)).toBeNull();
    expect(within(welcome).getByRole("button", { name: /Connect Cadenza Hosted/ })).toBeTruthy();
    fireEvent.click(within(welcome).getByRole("button", { name: "Add another source" }));
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Welcome to Cadenza" })).toBeNull());
    expect(services.sources.getState().adding).toBe(true);
    act(() => services.sources.setAdding(false));
    history.replaceState(null, "", "/settings");
    fireEvent.click(screen.getByRole("button", { name: "Show the welcome again" }));
    expect(location.pathname).toBe("/");
    expect(await screen.findByRole("dialog", { name: "Welcome to Cadenza" })).toBeTruthy();
    services.sources.stop();
  });

  it("stays away when the library could not be loaded, which says nothing about a first visit", async () => {
    welcomePref.set("new");
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => ({ status: 503, body: { error: { kind: "internal", message: "down" } } }),
    });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    expect(await screen.findByRole("button", { name: "Try again" })).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    services.sources.stop();
  });

  it("starts with Pair a CLI, which opens Settings → Devices to pair", async () => {
    welcomePref.set("new");
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([]) });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const welcome = await screen.findByRole("dialog", { name: "Welcome to Cadenza" });
    fireEvent.click(within(welcome).getByRole("button", { name: /Pair a CLI/ }));
    expect(location.pathname + location.search).toBe("/settings/clients?pair");
    expect(welcomePref.get()).toBe("done");
    services.sources.stop();
  });

  it("on your own server says what to do while the installer pairs, and that the CLI is paired once it is", async () => {
    welcomePref.set("new");
    let machines: unknown[] = [];
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/machines": () => ({ body: { machines } }),
    });
    const told = new Set<Parameters<typeof services.onChange>[0]>();
    const onChange: typeof services.onChange = (hear) => {
      told.add(hear);
      return () => told.delete(hear);
    };
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, { ...services, onChange });
    const welcome = within(await screen.findByRole("dialog", { name: "Welcome to Cadenza" }));
    expect(welcome.getByText(/^The installer pairs this computer by itself\./)).toBeTruthy();
    // No button names another one: a screen reader and voice control go by these words.
    expect(welcome.getAllByRole("button", { name: /Not now/ })).toHaveLength(1);
    expect(welcome.getByRole("status").textContent).toBe("Read what your agents make, and answer when they ask.");
    machines = [{ id: "m_1", name: "vm-03", last_seen_at: Date.now() }];
    act(() => told.forEach((hear) => hear({ seq: 1, kind: "machine.changed", at: 1 })));
    await welcome.findByText(/^Your CLI is paired/);
    expect(welcome.getByRole("status").textContent).toBe("Your CLI is paired. Start a new agent session.");
    expect(welcome.getByRole("button", { name: /Pair another CLI/ })).toBeTruthy();
    fireEvent.click(welcome.getByRole("button", { name: "Done" }));
    expect(welcomePref.get()).toBe("done");
    services.sources.stop();
  });

  it("on your own server, Connect Cadenza Hosted goes to Settings → Sharing to publish from it", async () => {
    welcomePref.set("new");
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([]) });
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const welcome = await screen.findByRole("dialog", { name: "Welcome to Cadenza" });
    expect(within(welcome).getByText(/Your library stays here/)).toBeTruthy();
    fireEvent.click(within(welcome).getByRole("button", { name: /Connect Cadenza Hosted/ }));
    expect(location.pathname + location.search).toBe("/settings/sharing?connect=hosted");
    expect(services.sources.getState().sources).toHaveLength(0);
    services.sources.stop();
  });

  it("never mentions Cadenza Hosted when the server turned it off", async () => {
    welcomePref.set("new");
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([]) });
    act(() => {
      services.sources.setEnabled(true, "local", true);
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    const welcome = await screen.findByRole("dialog", { name: "Welcome to Cadenza" });
    expect(welcome.textContent).not.toMatch(/Hosted|cadenza\.mutex\.solutions/);
    services.sources.stop();
  });

  it("stays away when this server already has artifacts", async () => {
    welcomePref.set("new");
    const { services } = makeServices(routes);
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    expect(screen.queryByRole("dialog", { name: "Welcome to Cadenza" })).toBeNull();
    services.sources.stop();
  });
});
