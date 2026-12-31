/** The @name screen after every kind of sign-up, and every way past it: nobody gets stuck there. */
import { Profiler } from "react";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { own } from "@cadenza/app-state/test/names";
import { NameScreen } from "../features/names/NameScreen.tsx";
import { notFree, oldOwn } from "../features/names/fixtures.ts";
import { App } from "./App.tsx";
import { libPage, makeServices, renderWith, type Routes } from "./test/helpers.tsx";
import "./test/screens.ts";

const LIBRARY = /Nothing here yet/;
const asked = own({ ask_handle: true });

/** Somebody who has just signed in: this browser didn't know them before. */
function signUp(people: PeopleSettings | (() => ReturnType<Routes[string]>), routes: Routes = {}, role = "member") {
  const s = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, min_cli_version: "1.0.0", setup_needed: false } }),
    "GET /api/v1/me": () => ({ body: { owner_id: "o", role } }),
    "GET /api/v1/library": () => libPage([]),
    "GET /api/v1/people": typeof people === "function" ? people : () => ({ body: people }),
    "POST /api/v1/people": (c) => ({ body: { ...asked, ask_handle: false, ...(c.body as object) } }),
    ...routes,
  });
  renderWith(<App />, s.services);
  const posts = () => s.f.of("POST", "/api/v1/people").map((c) => c.body);
  return { ...s, posts };
}
/** The screen, once it has the focus: before that it doesn't listen yet, and what is typed shows a moment later. */
const screenShown = async () => {
  const title = await screen.findByRole("heading", { name: "Your @name" });
  await waitFor(() => expect(document.activeElement).toBe(title));
  return title;
};
const field = () => screen.getByLabelText("@name") as HTMLInputElement;
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));

beforeEach(() => {
  localStorage.clear();
  history.replaceState(null, "", "/");
});
afterEach(() => {
  vi.useRealTimers();
  localStorage.clear();
});

describe("the @name screen after signing up", () => {
  it("shows the kept name once, with the title focused, and Continue takes it", async () => {
    const { posts } = signUp(asked);
    const title = await screenShown();
    await waitFor(() => expect(document.activeElement).toBe(title));
    expect(field().value).toBe("mai.tran");
    expect(screen.getByText("Made from your email. You can change it now or later.")).toBeTruthy();
    expect(screen.getByText(/^People here share with you by this name\./)).toBeTruthy();
    expect(posts()).toEqual([{ handle_seen: true }]);
    press("Continue");
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
    expect(posts()).toEqual([{ handle_seen: true }, { handle: "mai.tran", handle_first: true }]);
  });

  it("says a name was made from the email only while the field holds that one", async () => {
    signUp(asked, { "POST /api/v1/people": () => Promise.reject(new TypeError("Failed to fetch")) });
    await screenShown();
    fireEvent.change(field(), { target: { value: "mai" } });
    expect(screen.queryByText(/^Made from your email/)).toBeNull();
    expect(screen.getByText("You can change it later.")).toBeTruthy();
    press("Continue");
    await screen.findByRole("alert");
    expect(screen.queryByText("You can change it later.")).toBeNull();
  });

  it("goes on with Not now, and nothing in the library reminds of it", async () => {
    const { posts } = signUp(asked);
    await screenShown();
    press("Not now");
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
    expect(posts()).toEqual([{ handle_seen: true }]);
    expect(document.body.textContent).not.toMatch(/@name|@mai/);
  });

  it("adds a Back step before the first paint of the name screen", () => {
    const { services } = makeServices({ "POST /api/v1/people": () => ({ body: asked }) });
    const before = history.length;
    // The profiler sees the commit after layout effects, before passive effects can run.
    let first: number | undefined;
    renderWith(
      <Profiler id="name" onRender={() => (first ??= history.length)}>
        <NameScreen people={asked} owner={false} onDone={vi.fn()} />
      </Profiler>,
      services,
    );
    expect(first).toBe(before + 1);
  });

  it("goes on with the browser's Back, still signed in", async () => {
    const { f } = signUp(asked);
    await screenShown();
    act(() => void window.dispatchEvent(new PopStateEvent("popstate")));
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(0);
  });

  it("says a name is not free and offers two; a press on one fills the field", async () => {
    signUp(asked, { "POST /api/v1/people": () => notFree("mai", "mai.47", "mai.82") });
    await screenShown();
    fireEvent.change(field(), { target: { value: "mai" } });
    press("Continue");
    expect((await screen.findByRole("alert")).textContent).toBe("@mai isn't available.");
    expect(field().getAttribute("aria-invalid")).toBe("true");
    press("@mai.47");
    expect(field().value).toBe("mai.47");
    expect(document.activeElement).toBe(field());
    expect(screen.queryByRole("alert")).toBeNull();
    press("Not now");
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
  });

  it("explains a name with letters it can't have, and offers one without them", async () => {
    const { posts } = signUp(asked);
    await screenShown();
    fireEvent.change(field(), { target: { value: "Mai Trần" } });
    press("Continue");
    expect((await screen.findByRole("alert")).textContent).toMatch(/^Use 2–32 lowercase letters/);
    expect(screen.getByRole("button", { name: "@mai.tran" })).toBeTruthy();
    expect(posts()).toEqual([{ handle_seen: true }]);
  });

  it.each([
    ["the connection is gone", () => Promise.reject(new TypeError("Failed to fetch"))],
    ["the server is in trouble", () => ({ status: 500, body: { error: { kind: "internal", message: "oops" } } })],
    [
      "the server refuses for a reason this app doesn't know",
      () => ({ status: 403, body: { error: { kind: "forbidden", message: "no" } } }),
    ],
  ])("goes on when %s", async (_, answer) => {
    signUp(asked, { "POST /api/v1/people": answer });
    await screenShown();
    press("Continue");
    expect((await screen.findByRole("alert")).textContent).toBe(
      "Couldn't save. You can continue. @mai.tran stays reserved for you, and you can change it in Settings → People.",
    );
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
    press("Continue");
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
  });

  it("doesn't promise that nothing was saved when the server can't be asked", async () => {
    let away = false;
    const gone = () => Promise.reject(new TypeError("Failed to fetch"));
    signUp(() => (away ? gone() : { body: asked }), { "POST /api/v1/people": gone });
    await screenShown();
    away = true;
    press("Continue");
    expect((await screen.findByRole("alert")).textContent?.trim()).toMatch(/^The server didn't respond, so your @name may not be saved\./);
    press("Continue");
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
  });

  it("can be left while a save hangs, and takes no letters that would be lost", async () => {
    signUp(asked, { "POST /api/v1/people": () => new Promise(() => undefined) });
    await screenShown();
    press("Continue");
    await waitFor(() => expect(field().readOnly).toBe(true));
    press("Not now");
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
  });

  it("goes away without an error when another tab chose a name meanwhile", async () => {
    signUp(asked, { "POST /api/v1/people": () => ({ body: own({ handle: "mai.vo", suggested: undefined }) }) });
    await screenShown();
    press("Continue");
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
  });

  it("greets the first owner as one, with an empty field when there is no email to make a name from; empty is Not now", async () => {
    const { posts } = signUp(own({ ask_handle: true, email: "", suggested: "reader.4821", suggested_from: "nothing" }), {}, "owner");
    await screenShown();
    expect(screen.getByText(/^You are the owner of this server\./)).toBeTruthy();
    expect(field().value).toBe("");
    expect(screen.getByText(/^For example your first name\./)).toBeTruthy();
    press("Continue");
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
    expect(posts()).toEqual([{ handle_seen: true }]);
  });
});

it("asks somebody new also in a browser where somebody else is signed in", async () => {
  localStorage.setItem("cadenza.signedIn", "1");
  localStorage.setItem("cadenza.account", "another");
  signUp(asked);
  expect(await screenShown()).toBeTruthy();
});

describe("no @name screen", () => {
  it("after a sign-out in another tab while the server was asked", async () => {
    let answer: (r: { body: object }) => void = () => undefined;
    const { f, posts } = signUp(() => new Promise((r) => (answer = r)));
    await waitFor(() => expect(f.of("GET", "/api/v1/people")).toHaveLength(1));
    localStorage.removeItem("cadenza.signedIn");
    act(() => void window.dispatchEvent(new StorageEvent("storage", { key: "cadenza.signedIn", oldValue: "1", newValue: null })));
    await screen.findByRole("heading", { name: "Sign in" });
    await act(async () => answer({ body: asked }));
    expect(screen.getByRole("heading", { name: "Sign in" })).toBeTruthy();
    expect([screen.queryByRole("heading", { name: "Your @name" }), posts()]).toEqual([null, []]);
  });

  it.each([
    ["it was shown before", own()],
    ["the name is live", own({ handle: "mai", suggested: undefined, ask_handle: true })],
    ["the server is older, or Local", { ...oldOwn(), ask_handle: true }],
  ])("when %s", async (_, people) => {
    const { posts } = signUp(people);
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Your @name" })).toBeNull();
    expect(posts()).toEqual([]);
  });

  it("when the server can't say", async () => {
    signUp(() => ({ status: 500, body: {} }));
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
  });

  it("when the server takes too long to say", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const { f } = signUp(() => new Promise(() => undefined));
    await waitFor(() => expect(f.of("GET", "/api/v1/people")).toHaveLength(1));
    expect(screen.queryByText(LIBRARY)).toBeNull();
    await act(() => vi.advanceTimersByTimeAsync(4000));
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
  });

  it("for somebody who came by a link, whose account isn't asked again either", async () => {
    history.replaceState(null, "", "/shared");
    const { posts } = signUp(asked, { "GET /api/v1/shared": () => ({ body: { items: [] } }) });
    await waitFor(() => expect(posts()).toEqual([{ handle_seen: true }]));
    expect(screen.queryByRole("heading", { name: "Your @name" })).toBeNull();
  });

  it("at a reload: this browser knows them, and the library doesn't wait for the question", async () => {
    localStorage.setItem("cadenza.signedIn", "1");
    localStorage.setItem("cadenza.account", "o");
    const { f } = signUp(asked);
    expect(await screen.findByText(LIBRARY)).toBeTruthy();
    expect(f.of("GET", "/api/v1/people")).toHaveLength(0);
  });

  it("while an app waits for the sign-in: it asks for the name itself", async () => {
    history.replaceState(null, "", "/signin?app_challenge=ch&app_redirect=cadenza%3A%2F%2Fsignin");
    const { f } = signUp(asked);
    expect(await screen.findByRole("heading", { name: "Sign in the app?" })).toBeTruthy();
    expect(f.of("GET", "/api/v1/people")).toHaveLength(0);
  });
});
