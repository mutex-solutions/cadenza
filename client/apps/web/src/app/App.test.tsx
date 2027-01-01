import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { memoryStorage } from "@cadenza/app-transport";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { stubPasskeys } from "../features/signin/webauthn.fake.ts";
import { App } from "./App.tsx";
import { sidebarPref } from "./prefs.ts";
import { navigate } from "./router.tsx";
import { fakeFetch, libItem, libPage, makeServices, renderWith, thread, threadView } from "./test/helpers.tsx";
import "./test/screens.ts";

vi.mock("@cadenza/viewer", () => ({
  loadMissed: () => undefined,
  loadThrough: () => undefined,
  commentHeadings: () => ({ labels: [], show() {}, remove() {} }),
  renderPost: (el: HTMLElement) => {
    el.textContent = "viewer";
    return { element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, countHeadings() {}, show() {}, destroy() {} };
  },
}));

const version = (setup_needed = false) => ({ body: { server: "1.0.0", api: 1, min_cli_version: "1.0.0", setup_needed } });
const unauthorized = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials", fix: "log in" } } };
const passwordOnly = { "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }) };
const signedIn = {
  ...passwordOnly,
  "GET /api/v1/version": () => version(),
  "GET /api/v1/me": () => ({ body: { owner_id: "o" } }),
  "GET /api/v1/threads": () => ({ body: { threads: [] } }),
};

/** An artifact from Claude Code waiting for a review. */
function reviewView() {
  return threadView("t1", {
    thread: thread("t1", { title: "Checkout redesign" }),
    questions: [
      {
        id: "q_r",
        post_id: "p_1",
        text_html: "<p>Turn it on?</p>",
        waiting: true,
        status: "open",
        review: true,
        created_at: Date.now() - 1000,
      },
    ],
  });
}

beforeEach(() => {
  history.replaceState(null, "", "/");
  sidebarPref.set(true);
});

afterEach(() => {
  vi.unstubAllGlobals();
  Reflect.deleteProperty(navigator, "serviceWorker");
});

function stubCacheStorage(keys = ["cadenza-shell-v2", "other"]) {
  const postMessage = vi.fn();
  const deleted: string[] = [];
  vi.stubGlobal("caches", {
    keys: vi.fn(async () => keys),
    delete: vi.fn(async (key: string) => {
      deleted.push(key);
      return true;
    }),
  });
  Object.defineProperty(navigator, "serviceWorker", {
    value: { controller: { postMessage } },
    configurable: true,
  });
  return { postMessage, deleted };
}

describe("previewing the sign-in page", () => {
  it("shows a signed-in admin the page, with nothing on it to press", async () => {
    history.replaceState(null, "", "/signin/preview");
    const { services } = makeServices({
      ...signedIn,
      "GET /api/v1/auth/methods": () => ({ body: { passkey: true, email_link: true, password: false } }),
    });
    renderWith(<App />, services);
    expect(await screen.findByText(/^Preview: this is the page people see/)).toBeTruthy();
    const email = await screen.findByLabelText("Email");
    expect(email.closest("[inert]")).toBeTruthy();
    expect(location.pathname).toBe("/signin/preview");
    history.replaceState(null, "", "/");
  });
});

describe("signed out on a page for keys", () => {
  it("goes to the sign-in page, which comes back, and shows no sign-in there", async () => {
    history.replaceState(null, "", "/settings/agent-keys/kr_1");
    const go = vi.spyOn(location, "replace").mockImplementation(() => undefined);
    const { services } = makeServices({ ...signedIn, "GET /api/v1/me": () => unauthorized });
    renderWith(<App />, services);
    await waitFor(() => expect(go).toHaveBeenCalledWith("/signin?return=%2Fsettings%2Fagent-keys%2Fkr_1"));
    expect(document.querySelector("input")).toBeNull();
    history.replaceState(null, "", "/");
  });
});

describe("handing the sign-in to an app", () => {
  it("asks before a signed-in browser signs an app in", async () => {
    history.replaceState(null, "", "/signin?app_challenge=ch&app_redirect=cadenza%3A%2F%2Fsignin");
    const { services, f } = makeServices({
      ...signedIn,
      "GET /api/v1/library": () => libPage([]),
      "POST /api/v1/auth/app/code": () => ({ body: { url: "cadenza://signin?code=c" } }),
    });
    renderWith(<App />, services);
    const heading = await screen.findByRole("heading", { name: "Sign in the app?" });
    expect(heading.closest("main.auth")).toBeTruthy();
    expect(screen.getAllByText(location.host).length).toBeGreaterThan(0);
    expect(f.of("POST", "/api/v1/auth/app/code")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(f.of("POST", "/api/v1/auth/app/code")).toHaveLength(0);
  });
});

describe("the sign-in page of somebody signed in", () => {
  it("offers another account, signs out only when asked, and comes back to the invitation after signing in", async () => {
    history.replaceState(null, "", "/signin?other=1&return=%2Finvites%2Fcz_in_x");
    let session = true;
    const { services, f } = makeServices({
      ...signedIn,
      "GET /api/v1/me": () => (session ? { body: { owner_id: "o" } } : unauthorized),
      "POST /api/v1/auth/logout": () => {
        session = false;
        return { status: 204 };
      },
      "POST /api/v1/auth/login": () => ({ body: { token: "t", expires: 1 } }),
    });
    const go = vi.spyOn(location, "assign").mockImplementation(() => undefined);
    renderWith(<App />, services);
    const out = await screen.findByRole("button", { name: "Sign out and continue" });
    expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(0);
    fireEvent.click(out);
    fireEvent.change(await screen.findByLabelText("Password"), { target: { value: "right" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("/invites/cz_in_x"));
  });

  it("goes to the page they came for, and only to one of this server", async () => {
    const go = vi.spyOn(location, "replace").mockImplementation(() => undefined);
    const open = (address: string) => {
      history.replaceState(null, "", address);
      return renderWith(<App />, makeServices({ ...signedIn, "GET /api/v1/library": () => libPage([]) }).services);
    };
    const { unmount } = open("/signin?return=%2Fl%2Fabc%3Fx%3D1");
    await waitFor(() => expect(go).toHaveBeenCalledWith("/l/abc?x=1"));
    unmount();
    go.mockClear();
    for (const elsewhere of ["https://evil.test/", "//evil.test/", "/\\evil.test", "javascript:alert(1)"]) {
      const page = open("/signin?return=" + encodeURIComponent(elsewhere));
      await waitFor(() => expect(location.pathname + location.search).toBe("/"));
      page.unmount();
    }
    expect(go).not.toHaveBeenCalled();
  });

  it("shows why a sign-in failed on the way back, then opens the app", async () => {
    history.replaceState(null, "", "/signin?error=sso_sign_in_again");
    const { services, f } = makeServices({ ...signedIn, "GET /api/v1/library": () => libPage([]) });
    renderWith(<App />, services);
    expect((await screen.findByRole("alert")).textContent).toMatch(/^To connect your company account, sign in again first/);
    fireEvent.click(screen.getByRole("button", { name: "Back to Cadenza" }));
    await waitFor(() => expect(location.pathname + location.search).toBe("/"));
    expect(screen.queryByText(/^To connect your company account, sign in again first/)).toBeNull();
    expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(0);
  });

  it("stays in the app when they keep their account", async () => {
    history.replaceState(null, "", "/signin?other=1&return=%2Finvites%2Fcz_in_x");
    const { services, f } = makeServices({ ...signedIn, "GET /api/v1/library": () => libPage([]) });
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Stay signed in" }));
    await waitFor(() => expect(location.pathname + location.search).toBe("/"));
    expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(0);
  });
});

describe("email verification link", () => {
  it("opens the verification page without signing in", async () => {
    history.replaceState(null, "", "/account/verify-email#token=tok1");
    expect(location.pathname).toBe("/account/verify-email");
    const { services, f } = makeServices({ "POST /api/v1/auth/email/verify": () => ({ body: {} }) });
    renderWith(<App />, services);
    expect(await screen.findByRole("heading", { name: "Email verified" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email/verify")[0]!.body).toEqual({ token: "tok1" });
  });
});

describe("first run and login", () => {
  it("asks for a new password on first run and saves it", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/version": () => version(true),
      "POST /api/v1/auth/setup": () => ({ body: { token: "t", expires: 1 } }),
      "GET /api/v1/me": () => ({ body: { owner_id: "o" } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/library": () => libPage([]),
    });
    renderWith(<App />, services);
    expect(await screen.findByRole("heading", { name: "Set your password" })).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "hunter22" } });
    fireEvent.change(screen.getByLabelText("Type it again"), { target: { value: "different" } });
    fireEvent.click(screen.getByRole("button", { name: "Save password" }));
    expect(await screen.findByText("The two passwords are different.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/setup")).toHaveLength(0);

    fireEvent.change(screen.getByLabelText("Type it again"), { target: { value: "hunter22" } });
    fireEvent.click(screen.getByRole("button", { name: "Save password" }));
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
    const call = f.of("POST", "/api/v1/auth/setup")[0]!;
    expect(call.body).toEqual({ password: "hunter22" });
  });

  it("keeps a wrong setup code in the form, then finishes with the right one", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { ...version(true).body, setup_by_email: true } }),
      "POST /api/v1/auth/setup/email": () => ({ body: { attempt: "att1", expires: 1, resend_in: 30 } }),
      "POST /api/v1/auth/setup": (c) =>
        (c.body as { email_code: string }).email_code === "123456"
          ? { body: { token: "t", expires: 1 } }
          : {
              status: 401,
              body: {
                error: { kind: "unauthorized", message: "that code isn't right: 4 tries left", fix: "check the code in the newest email" },
              },
            },
    });
    renderWith(<App />, services);
    fireEvent.change(await screen.findByLabelText("Email"), { target: { value: "owner@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Email me a setup code" }));
    fireEvent.change(await screen.findByLabelText("Code"), { target: { value: "000000" } });
    fireEvent.click(screen.getByRole("button", { name: "Finish setup" }));
    expect(await screen.findByText(/That code isn't right: 4 tries left/)).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Finish setting up" })).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Code"), { target: { value: "123456" } });
    fireEvent.click(screen.getByRole("button", { name: "Finish setup" }));
    expect(await screen.findByRole("heading", { name: "Add a passkey" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/setup")).toHaveLength(2);
  });

  it("on a server locked to its owner's address, sets up by emailed code with the terms, without a password", async () => {
    const legal = { terms_url: "https://example.com/terms", terms_version: "2026-12" };
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { ...version(true).body, setup_by_email: true, legal } }),
      "POST /api/v1/auth/setup/email": () => ({ body: { attempt: "att1", expires: 1, resend_in: 30 } }),
      "POST /api/v1/auth/setup": () => ({ body: { token: "t", expires: 1 } }),
      "GET /api/v1/me": () => ({ body: { owner_id: "o", needs_passkey: true } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/library": () => libPage([]),
    });
    renderWith(<App />, services);
    expect(await screen.findByRole("heading", { name: "Set up this server" })).toBeTruthy();
    expect(screen.queryByLabelText("Setup token")).toBeNull();
    expect(screen.queryByLabelText("Password")).toBeNull();
    fireEvent.change(screen.getByLabelText("Email"), { target: { value: "owner@example.com" } });
    fireEvent.click(screen.getByRole("button", { name: "Email me a setup code" }));
    expect(await screen.findByRole("heading", { name: "Finish setting up" })).toBeTruthy();
    expect(screen.getByText("Enter the code we sent to owner@example.com.")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Code"), { target: { value: "123456" } });
    const finish = screen.getByRole("button", { name: "Finish setup" }) as HTMLButtonElement;
    fireEvent.click(finish);
    expect(await screen.findByText("Accept the terms to finish setting up.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/setup")).toHaveLength(0);
    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(finish);
    expect(await screen.findByRole("heading", { name: "Add a passkey" })).toBeTruthy();
    expect(screen.getByText("You're set up. You'll sign in with a code emailed to owner@example.com.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/setup")[0]!.body).toEqual({ attempt: "att1", email_code: "123456", accept_terms: "2026-12" });
    fireEvent.click(screen.getByRole("button", { name: "Not now" }));
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  });

  it("finishes setup from the emailed link without a password, offers a passkey, and clears the link from the address", async () => {
    history.replaceState(null, "", "/setup/email#token=tok1&email=owner%40example.com");
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { ...version(true).body, setup_by_email: true } }),
      "POST /api/v1/auth/setup": () => ({ body: { token: "t", expires: 1 } }),
      "GET /api/v1/me": () => ({ body: { owner_id: "o", needs_passkey: true } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/library": () => libPage([]),
    });
    renderWith(<App />, services);
    expect(await screen.findByRole("heading", { name: "Finish setting up" })).toBeTruthy();
    expect(
      screen.getByText(
        "Your email is confirmed. You'll sign in with a code emailed to owner@example.com: add a passkey for a faster sign-in.",
      ),
    ).toBeTruthy();
    expect(location.hash).toBe("");
    expect(screen.queryByLabelText("Password")).toBeNull();
    expect(screen.queryByLabelText("Setup token")).toBeNull();
    expect(screen.queryByRole("checkbox")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Finish setup" }));
    expect(await screen.findByRole("heading", { name: "Add a passkey" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/setup")[0]!.body).toEqual({ email_token: "tok1" });
    fireEvent.click(screen.getByRole("button", { name: "Not now" }));
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  });

  it("keeps a refused setup link on the setup page, with the server's error", async () => {
    history.replaceState(null, "", "/setup/email#token=tok1&email=owner%40example.com");
    const { services } = makeServices({
      "GET /api/v1/version": () => ({ body: { ...version(true).body, setup_by_email: true } }),
      "POST /api/v1/auth/setup": () => ({
        status: 401,
        body: { error: { kind: "unauthorized", message: "this link was asked for in another browser", fix: "open it there" } },
      }),
    });
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Finish setup" }));
    expect(await screen.findByText(/This link was asked for in another browser/)).toBeTruthy();
    expect(screen.getByRole("heading", { name: "Finish setting up" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Sign in" })).toBeNull();
  });

  it("asks to accept the terms before finishing setup from the link, when the server has terms", async () => {
    history.replaceState(null, "", "/setup/email#token=tok1");
    const legal = { terms_url: "https://example.com/terms", terms_version: "2026-12" };
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { ...version(true).body, setup_by_email: true, legal } }),
      "POST /api/v1/auth/setup": () => ({ body: { token: "t", expires: 1 } }),
    });
    renderWith(<App />, services);
    expect(await screen.findByText(/a code emailed to your email address/)).toBeTruthy();
    const finish = screen.getByRole("button", { name: "Finish setup" }) as HTMLButtonElement;
    fireEvent.click(finish);
    expect(await screen.findByText("Accept the terms to finish setting up.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/setup")).toHaveLength(0);
    fireEvent.click(screen.getByRole("checkbox"));
    fireEvent.click(finish);
    expect(await screen.findByRole("heading", { name: "Add a passkey" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/setup")[0]!.body).toEqual({ email_token: "tok1", accept_terms: "2026-12" });
  });

  it("logs in, shows the server's error with its fix, then the library", async () => {
    let in_ = false;
    const { services, f } = makeServices({
      "GET /api/v1/version": () => version(),
      "GET /api/v1/me": () => (in_ ? { body: { owner_id: "o" } } : unauthorized),
      ...passwordOnly,
      "POST /api/v1/auth/login": (c) => {
        in_ = (c.body as { password: string }).password === "right";
        return in_
          ? { body: { token: "t", expires: 1 } }
          : { status: 401, body: { error: { kind: "unauthorized", message: "Wrong password.", fix: "Check caps lock." } } };
      },
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/library": () => libPage([libItem("t1", { title: "Checkout redesign" })]),
    });
    renderWith(<App />, services);
    fireEvent.change(await screen.findByLabelText("Password"), { target: { value: "wrong" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    expect(await screen.findByText("Wrong password.")).toBeTruthy();
    expect(screen.getByText("Check caps lock.")).toBeTruthy();

    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "right" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    expect(await screen.findByText("Checkout redesign")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/login")).toHaveLength(2);
  });

  it("goes back to login and clears the offline copy when the session expires", async () => {
    let expired = false;
    const storage = memoryStorage({
      "sync:v1": { v: 1, inbox: [thread("t1")], threads: {}, order: [], cursor: 1 },
    });
    const { services } = makeServices(
      {
        ...signedIn,
        "GET /api/v1/library": () => (expired ? unauthorized : libPage([])),
      },
      { storage },
    );
    renderWith(<App />, services);
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
    expired = true;
    await act(() => services.library.reload());
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    await waitFor(() => expect(storage.dump()["sync:v1"]).toBeUndefined());
    expect(services.sync.getState().inbox).toEqual([]);
  });

  it("shows a retry screen when the server can't be reached on first open", async () => {
    const { services } = makeServices({}, { fetch: (async () => Promise.reject(new TypeError("offline"))) as typeof fetch });
    renderWith(<App />, services);
    expect(await screen.findByText("Can't open Cadenza")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Try again" })).toBeTruthy();
  });

  it.each([200, 404, 503])(
    "opens the saved copy behind a proxy's page with status %i, and the library by itself once the server is back",
    async (status) => {
      localStorage.setItem("cadenza.signedIn", "1");
      const f = fakeFetch({
        ...signedIn,
        "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
        "GET /api/v1/library": () => libPage([libItem("t1", { title: "Back again" })]),
      });
      let away = true;
      const { services } = makeServices(
        {},
        {
          fetch: ((input, init) =>
            away ? Promise.resolve(new Response("<!doctype html><h1>Restarting</h1>", { status })) : f.fetch(input, init)) as typeof fetch,
          storage: memoryStorage({ "sync:v1": { v: 1, inbox: [], threads: {}, order: [], cursor: 1 } }),
          pollMs: 10,
        },
      );
      renderWith(<App />, services);
      expect(await screen.findByRole("heading", { level: 1, name: /Library/ })).toBeTruthy();
      await waitFor(() => expect(services.library.getState().error).toBeTruthy());
      expect(screen.queryByText("Can't open Cadenza")).toBeNull();
      away = false;
      expect(await screen.findByText("Back again")).toBeTruthy();
      localStorage.removeItem("cadenza.signedIn");
    },
  );

  it("draws the sign-in page on the shared sign-in layout", async () => {
    const { services } = makeServices({
      "GET /api/v1/version": () => version(),
      "GET /api/v1/me": () => unauthorized,
      ...passwordOnly,
    });
    renderWith(<App />, services);
    const heading = await screen.findByRole("heading", { name: "Sign in" });
    expect(heading.closest("main.auth")).toBeTruthy();
  });
});

describe("shell", () => {
  const routes = {
    ...signedIn,
    "GET /api/v1/library": () =>
      libPage([libItem("t1", { title: "Checkout redesign", needs_you: true, open_questions: 1 }), libItem("t2")]),
    "GET /api/v1/threads/t1": () => ({
      body: { thread: thread("t1", { title: "Checkout redesign" }), posts: [], questions: [], replies: [] },
    }),
    "POST /api/v1/threads/t1/read": () => ({ body: {} }),
    "GET /api/v1/artifacts/t1/access": () => ({ body: { artifact_id: "t1", rule: "follow", hidden: false, grants: [] } }),
    "GET /api/v1/access": () => ({ body: { level: 2 } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /api/v1/machines": () => ({ body: { machines: [] } }),
    "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
  };

  it("adds a block between parts of an agent page and keeps the form after a stale save", async () => {
    history.replaceState(null, "", "/a/t1");
    const block = { kind: "block", name: "week-card", source: "agent", version: 1, group: "yours" };
    const { services, f } = makeServices({
      ...routes,
      "GET /api/v1/version": () => ({ body: { ...version().body, features: ["templates"] } }),
      "GET /api/v1/threads/t1": () => ({ body: threadView("t1") }),
      "GET /api/v1/catalog": () => ({ body: { items: [block], recent: [] } }),
      "GET /api/v1/catalog/block/week-card": () => ({ body: { entry: block, definition: { fields: [{ name: "label", type: "text" }] } } }),
      "POST /api/v1/artifacts/t1/page": () => ({ status: 409, body: { error: { kind: "conflict", message: "a newer version is ready" } } }),
    });
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }, { timeout: 2000 }));
    fireEvent.click((await screen.findAllByRole("button", { name: "Add a block here" }))[1]!);
    fireEvent.click(await screen.findByText("Week card"));
    const input = (await screen.findByLabelText("Label")) as HTMLInputElement;
    fireEvent.change(input, { target: { value: "Keep me" } });
    fireEvent.click(screen.getByText("Save version"));
    expect(await screen.findByText("A newer version is ready.")).toBeTruthy();
    expect(input.value).toBe("Keep me");
    expect(f.of("POST", "/api/v1/artifacts/t1/page")[0]?.body).toEqual({
      save_id: expect.any(String) as string,
      base_version: 1,
      add: { at: 1, block: "week-card", data: { label: "Keep me" } },
    });
  });

  it("lands on the full-page library and counts what needs you in the tab title", async () => {
    const { services } = makeServices(routes);
    renderWith(<App />, services);
    expect(await screen.findByRole("heading", { level: 1, name: /Library/ })).toBeTruthy();
    await waitFor(() => expect(document.title).toBe("(1) Library · Cadenza"));
    expect(screen.queryByText("Cadenza · a product of Mutex Solutions")).toBeNull();
  });

  it("names the open artifact or page in the tab title", async () => {
    const { services } = makeServices(routes);
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("link", { name: /^Checkout redesign/ }));
    await waitFor(() => expect(document.title).toBe("(1) Checkout redesign · Cadenza"));
    act(() => navigate("/settings"));
    await waitFor(() => expect(document.title).toBe("(1) Settings · Cadenza"));
    act(() => navigate("/admin"));
    await waitFor(() => expect(document.title).toBe("(1) Admin · Cadenza"));
    act(() => navigate("/settings/licences"));
    await waitFor(() => expect(document.title).toBe("(1) Open-source licences · Cadenza"));
  });

  it("opens an artifact at /a/<id> beside the sidebar, and hides and shows the sidebar", async () => {
    const { services } = makeServices(routes);
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("link", { name: /^Checkout redesign/ }));
    expect(location.pathname).toBe("/a/t1");
    const side = await screen.findByRole("complementary", { name: "Sidebar" });
    expect(side.querySelector("[aria-current='page']")?.textContent).toContain("Checkout redesign");
    expect(await screen.findByText("Nothing here yet.")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Hide sidebar" }));
    expect(screen.queryByRole("complementary", { name: "Sidebar" })).toBeNull();
    const nav = screen.getByRole("navigation", { name: "Where this is" });
    expect(nav.textContent).toMatch(/^Library›\s*vm-03›\s*shop-web›\s*Checkout redesign/);
    fireEvent.keyDown(document.body, { key: "L", shiftKey: true });
    expect(await screen.findByRole("complementary", { name: "Sidebar" })).toBeTruthy();
  });

  it("sends old thread links to the artifact address, keeping the query", async () => {
    history.replaceState(null, "", "/t/t1?x=1");
    const { services } = makeServices(routes);
    renderWith(<App />, services);
    await waitFor(() => expect(location.pathname + location.search).toBe("/a/t1?x=1"));
  });

  it("shows a not-found page for unknown paths", async () => {
    history.replaceState(null, "", "/nope");
    const { services } = makeServices({ ...signedIn, "GET /api/v1/library": () => libPage([]) });
    renderWith(<App />, services);
    expect(await screen.findByRole("heading", { level: 1, name: "There's no page at /nope." })).toBeTruthy();
    fireEvent.click(screen.getByRole("link", { name: "Go to the library" }));
    expect(location.pathname).toBe("/");
  });

  it("logs out from settings", async () => {
    history.replaceState(null, "", "/settings/server");
    const { services, f } = makeServices({
      ...signedIn,
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/notifications": () => ({ body: { items: [] } }),
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(1);
    expect(services.library.getState()).toMatchObject({ items: [], ready: false, loading: false });
    expect(services.library.getState().counts).toBeUndefined();
  });

  it("logs out from settings at the moment the page shows, before the page has asked for the library", async () => {
    const open = () => {
      history.replaceState(null, "", "/settings/server");
      const { services } = makeServices({
        ...signedIn,
        "GET /api/v1/library": () => libPage([]),
        "GET /api/v1/notifications": () => ({ body: { items: [] } }),
        "POST /api/v1/auth/logout": () => ({ body: {} }),
      });
      return { services, ...renderWith(<App />, services) };
    };
    // Once before, so that the whole page shows in one step.
    const before = open();
    await screen.findByRole("button", { name: "Sign out" });
    before.unmount();

    const { services } = open();
    await new Promise<void>((pressed) => {
      const shown = new MutationObserver(() => {
        const button = screen.queryByRole("button", { name: "Sign out" });
        if (!button) return;
        shown.disconnect();
        button.click();
        pressed();
      });
      shown.observe(document.body, { childList: true, subtree: true });
    });
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    expect(services.library.getState()).toMatchObject({ ready: false, loading: false });
  });

  it("takes the page down before it empties the library, so nothing on it loads the library again", async () => {
    history.replaceState(null, "", "/settings/server");
    const storage = memoryStorage();
    let dropped = () => {};
    const dropping = new Promise<void>((done) => (dropped = done));
    const drop = vi.spyOn(storage, "delete").mockReturnValue(dropping);
    const { services, f } = makeServices(
      {
        ...signedIn,
        "GET /api/v1/library": () => libPage([libItem("t1", { title: "Alice work" })]),
        "GET /api/v1/notifications": () => ({ body: { items: [] } }),
        "POST /api/v1/auth/logout": () => ({ body: {} }),
      },
      { storage },
    );
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    // The browser is slow to drop its saved copy, and you press the library's link meanwhile.
    await waitFor(() => expect(drop).toHaveBeenCalled());
    const asked = f.of("GET", "/api/v1/library").length;
    act(() => navigate("/"));
    expect(screen.queryByRole("searchbox")).toBeNull();
    dropped();
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    expect(f.of("GET", "/api/v1/library")).toHaveLength(asked);
    expect(services.library.getState()).toMatchObject({ items: [], ready: false, loading: false });
  });

  it("takes your search out of the address that Back leads to after signing out", async () => {
    const { services } = makeServices({
      ...signedIn,
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/notifications": () => ({ body: { items: [] } }),
      "POST /api/v1/auth/logout": () => ({ body: {} }),
    });
    renderWith(<App />, services);
    fireEvent.change(await screen.findByRole("searchbox"), { target: { value: "private words" } });
    // Typed before the page follows the library, the words reach the address a moment later.
    await waitFor(() => expect(location.search).toBe("?q=private+words"));
    const entry = history.state as unknown;
    act(() => navigate("/settings/server"));
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    // What Back does: the library's entry is the current one again.
    history.replaceState(entry, "", "/?q=private+words");
    act(() => void dispatchEvent(new PopStateEvent("popstate")));
    expect(location.pathname + location.search).toBe("/");
    // The templates keep their search in the address too.
    history.replaceState(entry, "", "/templates/browse?q=private+words");
    act(() => void dispatchEvent(new PopStateEvent("popstate")));
    expect(location.pathname + location.search).toBe("/templates/browse");
    // An address somebody opens at sign-in is theirs.
    history.replaceState(null, "", "/?q=opened");
    act(() => void dispatchEvent(new PopStateEvent("popstate")));
    expect(location.search).toBe("?q=opened");
  });

  it("resets the library after logout so the next account fetches its own rows", async () => {
    history.replaceState(null, "", "/settings/server");
    let phase: "a" | "b" = "a";
    const { services, f } = makeServices({
      "GET /api/v1/version": () => version(),
      "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
      "GET /api/v1/me": () => ({ body: { owner_id: phase } }),
      "GET /api/v1/library": () =>
        libPage(phase === "a" ? [libItem("t1", { title: "Alice work" })] : [libItem("t2", { title: "Bob work" })]),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
      "GET /api/v1/notifications": () => ({ body: { items: [] } }),
      "POST /api/v1/auth/logout": () => {
        phase = "b";
        return { body: {} };
      },
      "POST /api/v1/auth/login": () => ({ body: { token: "t", expires: 1 } }),
    });
    renderWith(<App />, services);
    // Settings is a page of its own: open the library from its back bar, before and after.
    fireEvent.click(await screen.findByRole("link", { name: "Library" }));
    expect(await screen.findByText("Alice work")).toBeTruthy();
    const before = f.of("GET", "/api/v1/library").length;
    history.pushState(null, "", "/settings/server");
    dispatchEvent(new PopStateEvent("popstate"));
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    fireEvent.change(await screen.findByLabelText("Password"), { target: { value: "pw" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    fireEvent.click(await screen.findByRole("link", { name: "Library" }));
    expect(await screen.findByText("Bob work")).toBeTruthy();
    expect(screen.queryByText("Alice work")).toBeNull();
    expect(f.of("GET", "/api/v1/library").length).toBeGreaterThan(before);
  });

  it("keeps artifact shortcuts in the reading pane while a sidebar row is focused", async () => {
    const { services, f } = makeServices({
      ...routes,
      "GET /api/v1/library": () =>
        libPage([
          libItem("t1", { title: "Checkout redesign", needs_you: true, open_questions: 1 }),
          libItem("t2", { title: "Other artifact" }),
        ]),
      "GET /api/v1/threads/t1": () => ({ body: reviewView() }),
      "GET /api/v1/machines": () => ({ body: { machines: [{ id: "m1", name: "vm0", created_at: 0, last_seen_at: 0, sessions: 1 }] } }),
      "GET /api/v1/sessions": () => ({
        body: { sessions: [{ id: "s1", machine_id: "m1", machine: "vm0", agent: "codex", repo: "x", created_at: 0, last_used_at: 0 }] },
      }),
      "GET /api/v1/access-requests": () => ({
        body: {
          requests: [
            {
              id: "ar_1",
              artifact_id: "t1",
              session_id: "s1",
              machine_id: "m1",
              reason: "need it",
              status: "open",
              created_at: Date.now() - 1000,
              expires_at: Date.now() + 100_000,
            },
          ],
        },
      }),
      "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }),
      "POST /api/v1/access-requests/ar_1/decide": () => ({ body: {} }),
      "POST /api/v1/artifacts/t2/star": () => ({ body: {} }),
      "POST /api/v1/artifacts/t1/star": () => ({ body: {} }),
    });
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("link", { name: /^Checkout redesign/ }));
    await screen.findByRole("heading", { level: 1, name: "Checkout redesign" });
    await screen.findByRole("region", { name: /wants to read this/ });
    const row = await screen.findByRole("link", { name: /^Other artifact/ });
    act(() => row.focus());
    for (const k of ["a", "n", "c", "s"]) act(() => void fireEvent.keyDown(document.body, { key: k }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t2/star")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/artifacts/t1/star")).toHaveLength(0);
    expect(f.of("POST", "/api/v1/questions/q_r/answer")).toHaveLength(0);
    expect(f.of("POST", "/api/v1/access-requests/ar_1/decide")).toHaveLength(0);
  });

  it("uses one shared undo handler for Ctrl+Z on an artifact", async () => {
    const { services, f } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([libItem("t1", { title: "Checkout redesign" })]),
      "GET /api/v1/threads/t1": () => ({ body: reviewView() }),
      "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }),
      "POST /api/v1/replies/r_1/take-back": () => ({ body: {} }),
    });
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("link", { name: /^Checkout redesign/ }));
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    act(() => void fireEvent.keyDown(document.body, { key: "a" }));
    await screen.findByText("Approved. Sent to Claude Code");
    act(() => void fireEvent.keyDown(document.body, { key: "z", ctrlKey: true }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies/r_1/take-back")).toHaveLength(1));
  });

  it("clears private caches on logout even when the API is on another origin and logout fails", async () => {
    history.replaceState(null, "", "/settings/server");
    const { services } = makeServices(
      {
        ...signedIn,
        "GET /api/v1/library": () => libPage([]),
        "GET /api/v1/notifications": () => ({ body: { items: [] } }),
        "POST /api/v1/auth/logout": () => ({ status: 500, body: { error: { kind: "internal", message: "down" } } }),
      },
      { baseUrl: "https://api.example" },
    );
    const cached = stubCacheStorage();
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    await waitFor(() => expect(cached.deleted).toEqual(["cadenza-shell-v2"]));
    expect(cached.postMessage).toHaveBeenCalledWith({ type: "clear-private-caches" });
  });

  it("does not show account A's library to account B signing in with a passkey", async () => {
    history.replaceState(null, "", "/settings/server");
    stubPasskeys({ id: "cred-b" });
    let account: "a" | "b" = "a";
    const { services, f } = makeServices({
      ...signedIn,
      "GET /api/v1/me": () => ({ body: { owner_id: account } }),
      "GET /api/v1/auth/methods": () => ({ body: { passkey: true, email_link: false, password: false } }),
      "GET /api/v1/library": () =>
        libPage([libItem(account === "a" ? "tA" : "tB", { title: account === "a" ? "Alpha account" : "Beta account" })]),
      "GET /api/v1/notifications": () => ({ body: { items: [] } }),
      "POST /api/v1/auth/logout": () => ({ body: {} }),
      "POST /api/v1/auth/passkey/start": () => ({ body: { ceremony_id: "c1", options: { challenge: "x" } } }),
      "POST /api/v1/auth/passkey/finish": () => ({ body: { token: "t", expires: 1 } }),
    });
    renderWith(<App />, services);
    fireEvent.click(await screen.findByRole("link", { name: "Library" }));
    expect(await screen.findByRole("link", { name: /^Alpha account/ })).toBeTruthy();
    history.pushState(null, "", "/settings/server");
    dispatchEvent(new PopStateEvent("popstate"));
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    account = "b";
    fireEvent.click(await screen.findByRole("button", { name: "Continue with a passkey" }));
    fireEvent.click(await screen.findByRole("link", { name: "Library" }));
    expect(await screen.findByRole("link", { name: /^Beta account/ })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /^Alpha account/ })).toBeNull();
    expect(f.of("GET", "/api/v1/library").length).toBeGreaterThanOrEqual(2);
  });

  it("resets account state on a 401 so the next passkey sign-in loads its own library", async () => {
    stubPasskeys({ id: "cred-b" });
    let account: "a" | "b" = "a";
    let expired = false;
    const { services, f } = makeServices({
      ...signedIn,
      "GET /api/v1/me": () => ({ body: { owner_id: account } }),
      "GET /api/v1/auth/methods": () => ({ body: { passkey: true, email_link: false, password: false } }),
      "GET /api/v1/library": () =>
        expired
          ? unauthorized
          : libPage([libItem(account === "a" ? "tA" : "tB", { title: account === "a" ? "Alpha account" : "Beta account" })]),
      "POST /api/v1/auth/passkey/start": () => ({ body: { ceremony_id: "c1", options: { challenge: "x" } } }),
      "POST /api/v1/auth/passkey/finish": () => ({ body: { token: "t", expires: 1 } }),
    });
    renderWith(<App />, services);
    expect(await screen.findByRole("link", { name: /^Alpha account/ })).toBeTruthy();
    expired = true;
    await act(() => services.library.reload());
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    account = "b";
    expired = false;
    fireEvent.click(await screen.findByRole("button", { name: "Continue with a passkey" }));
    expect(await screen.findByRole("link", { name: /^Beta account/ })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /^Alpha account/ })).toBeNull();
    expect(f.of("GET", "/api/v1/library").length).toBeGreaterThanOrEqual(2);
  });

  it("opens the key list with ? and Settings with ,", async () => {
    const { services } = makeServices({
      ...signedIn,
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/notifications": () => ({ body: { items: [] } }),
    });
    renderWith(<App />, services);
    await screen.findByRole("heading", { level: 1, name: /Library/ });
    fireEvent.keyDown(document.body, { key: "?", shiftKey: true });
    const dlg = await screen.findByRole("dialog", { name: "Keys" });
    expect(dlg.textContent).toContain("Find an artifact");
    fireEvent.keyDown(dlg, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    fireEvent.keyDown(document.body, { key: "," });
    await waitFor(() => expect(location.pathname).toBe("/settings"));
    act(() => navigate("/"));
  });
});
