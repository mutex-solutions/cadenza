// What public/start.js asks for as the page opens, and that the app takes exactly those answers.
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { S } from "@cadenza/strings";
import { App } from "./App.tsx";
import { afterFirstScreen } from "./firstScreen.ts";
import { groupByPref } from "./prefs.ts";
import start from "../../public/start.js?raw";
import { fakeFetch, libItem, libPage, makeServices, renderWith, type Routes } from "./test/helpers.tsx";
import "./test/screens.ts";

const me = { body: { owner_id: "o" } };
const routes: Routes = {
  "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "public", setup_needed: false, features: ["give"] } }),
  "GET /api/v1/me": () => me,
  "GET /api/v1/threads": () => ({ body: { threads: [] } }),
  "GET /api/v1/shared": () => ({ body: { items: [] } }),
  "GET /api/v1/library": () => libPage([libItem("t1", { title: "Early plan" })]),
};
type Fake = ReturnType<typeof fakeFetch>;

/** Opens the page: start.js runs with the page's own fetch, then the app with another, so it shows who asked. */
function open(page: Fake = fakeFetch(routes), app = routes) {
  vi.stubGlobal("fetch", page.fetch);
  new Function(start)();
  return { page, ...makeServices(app) };
}
const asked = (f: Fake) => f.calls.map((c) => c.url).sort();
const library = "/api/v1/library?sessions=true&limit=50";

beforeEach(() => {
  history.replaceState(null, "", "/");
  localStorage.setItem("cadenza.signedIn", "a");
  groupByPref.set("client");
});
afterEach(() => {
  cleanup();
  groupByPref.set("client");
  window.cadenzaDropped?.stop();
  sessionStorage.clear();
  delete window.cadenzaEarly;
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("a file dropped before the app has loaded", () => {
  const drop = () => {
    const e = new Event("drop", { bubbles: true, cancelable: true });
    Object.assign(e, { dataTransfer: { types: ["Files"], files: [new File(["x"], "notes.txt")] } });
    act(() => void document.body.dispatchEvent(e));
    return e.defaultPrevented;
  };

  it("is offered for upload in the library", async () => {
    const { services } = open();
    expect(drop()).toBe(true);
    renderWith(<App />, services);
    expect((await screen.findByRole("dialog", { name: "Upload 1 file" })).textContent).toContain("notes.txt");
  });

  const signedOut: Routes = {
    ...routes,
    "GET /api/v1/me": () => ({ status: 401, body: { error: { kind: "unauthorized", message: "no credentials", fix: "log in" } } }),
    "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
  };
  const said = "1 file not uploaded";

  it("is kept through sign-in, whose page takes no more and says so", async () => {
    const { services } = open(fakeFetch(signedOut), signedOut);
    expect(drop()).toBe(true);
    renderWith(<App />, services);
    await screen.findByRole("heading", { name: "Sign in" });
    expect(screen.queryByText(said)).toBeNull();
    expect(drop()).toBe(true);
    expect(await screen.findByText(said)).toBeTruthy();
    expect(window.cadenzaDropped?.files).toHaveLength(1);
  });

  it.each(["return=%2Fsettings", "app_challenge=c&app_redirect=cadenza%3A%2F%2Fsignin"])(
    "is said not to be uploaded where the sign-in leads elsewhere: %s",
    async (search) => {
      history.replaceState(null, "", `/signin?${search}`);
      const { services } = open(fakeFetch(signedOut), signedOut);
      expect(drop()).toBe(true);
      renderWith(<App />, services);
      expect(await screen.findByText(said)).toBeTruthy();
      expect(window.cadenzaDropped?.files).toHaveLength(0);
    },
  );

  describe.each(["/account/verify-email", "/report", "/report/counter", "/signin/preview"])("on %s, which takes none,", (path) => {
    it.each(["before", "after"])("is said not to be uploaded, dropped %s the page shows", async (when) => {
      history.replaceState(null, "", path);
      const { services } = open(fakeFetch(signedOut), signedOut);
      if (when === "before") expect(drop()).toBe(true);
      renderWith(<App />, services);
      if (when === "after") {
        await screen.findByRole("heading", { level: 1 });
        expect(screen.queryByText(said)).toBeNull();
        expect(drop()).toBe(true);
      }
      expect(await screen.findByText(said)).toBeTruthy();
    });
  });

  it.each(["/account/verify-email", "/report"])(
    "is said where the app's messages show, on %s too, whose first screen comes with that place",
    async (path) => {
      history.replaceState(null, "", path);
      const { services } = open(fakeFetch(signedOut), signedOut);
      expect(drop()).toBe(true);
      renderWith(
        <>
          <App />
          <div id="notices" />
        </>,
        services,
      );
      expect((await screen.findByText(said)).closest("#notices")).not.toBeNull();
    },
  );

  it("doesn't break the page that got an older server's start.js, which can't listen again", async () => {
    const { services } = open(fakeFetch(signedOut), signedOut);
    delete window.cadenzaDropped?.start;
    const page = renderWith(<App />, services);
    await screen.findByRole("heading", { name: "Sign in" });
    expect(() => page.unmount()).not.toThrow();
  });

  it("is said not to be uploaded on the page after the one it waited on, once, and only its number is kept", async () => {
    const away = open(fakeFetch(signedOut), signedOut);
    expect(drop()).toBe(true);
    const page = renderWith(<App />, away.services);
    await screen.findByRole("heading", { name: "Sign in" });
    window.dispatchEvent(new Event("pagehide"));
    expect(sessionStorage.getItem("cadenza.filesLost")).toBe("1");
    page.unmount();
    window.cadenzaDropped?.stop();
    renderWith(<App />, open().services);
    expect(await screen.findByText(said)).toBeTruthy();
    expect(sessionStorage.getItem("cadenza.filesLost")).toBeNull();
  });

  it("is still kept while the app tries again after it could not open", async () => {
    let answer: () => unknown = () => ({ status: 500, body: { error: { kind: "internal", message: "broken" } } });
    const app: Routes = { ...routes, "GET /api/v1/me": () => answer() as never };
    const { services } = open(fakeFetch(app), app);
    renderWith(<App />, services);
    const again = await screen.findByRole("button", { name: "Try again" });
    const signIn = Promise.withResolvers<unknown>();
    answer = () => signIn.promise;
    fireEvent.click(again);
    await screen.findByText("Loading…");
    expect(drop()).toBe(true);
    signIn.resolve(me);
    expect((await screen.findByRole("dialog", { name: "Upload 1 file" })).textContent).toContain("notes.txt");
  });

  it("is not said to be lost when the browser goes back to the page that still has it", async () => {
    const { services } = open(fakeFetch(signedOut), signedOut);
    expect(drop()).toBe(true);
    renderWith(<App />, services);
    await screen.findByRole("heading", { name: "Sign in" });
    window.dispatchEvent(new Event("pagehide"));
    window.dispatchEvent(Object.assign(new Event("pageshow"), { persisted: true }));
    expect(sessionStorage.getItem("cadenza.filesLost")).toBeNull();
    expect(window.cadenzaDropped?.files).toHaveLength(1);
  });
});

describe("what the page asks for before the app has loaded", () => {
  it.each(["date", "client", "author"] as const)("is what the app needs for the rows, grouped by %s", async (by) => {
    groupByPref.set(by);
    const never = () => new Promise<never>(() => undefined);
    const { page, services } = open(fakeFetch(routes), {
      ...routes,
      "GET /api/v1/version": never,
      "GET /api/v1/me": never,
      "GET /api/v1/library": never,
    });
    await window.cadenzaEarly?.answers["/api/v1/version"];
    expect(page.calls).toHaveLength(3);
    // Asked by the app itself, none of the three is ever answered.
    renderWith(<App />, services);
    expect(await screen.findByRole("link", { name: /^Early plan/ })).toBeTruthy();
    expect(window.cadenzaEarly?.answers).toEqual({});
  });

  it("is asked again after a sign-in the page can't see in its cookies", async () => {
    localStorage.clear();
    let signedIn = false;
    const no = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };
    const fresh: Routes = {
      ...routes,
      "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "local", setup_needed: !signedIn } }),
      "GET /api/v1/me": () => (signedIn ? me : no),
      "POST /api/v1/auth/setup": () => {
        signedIn = true;
        return { body: { token: "t", expires: 1 } };
      },
    };
    const { services } = open(fakeFetch(fresh), fresh);
    renderWith(<App />, services);
    fireEvent.change(await screen.findByLabelText("Password"), { target: { value: "a long password" } });
    fireEvent.change(screen.getByLabelText("Type it again"), { target: { value: "a long password" } });
    fireEvent.click(screen.getByRole("button", { name: "Save password" }));
    expect(await screen.findByRole("link", { name: /^Early plan/ })).toBeTruthy();
  });

  it("the first Admin key uses the role from sign-in without waiting for another read", async () => {
    const { services } = open(fakeFetch({ ...routes, "GET /api/v1/me": () => ({ body: { owner_id: "o", role: "owner" } }) }), {
      ...routes,
      "GET /api/v1/me": () => new Promise<never>(() => undefined),
    });
    renderWith(<App />, services);
    await screen.findByRole("link", { name: /^Early plan/ });
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.keyDown(await screen.findByRole("menu"), { key: "a" });
    expect(location.pathname).toBe("/admin");
  });

  it("starts the early list only after the sign-in response fixes the replay point", async () => {
    const signIn = Promise.withResolvers<Response>();
    const parsed = Promise.withResolvers<void>();
    const version = new Response("{}");
    const copy = version.clone();
    vi.spyOn(version, "clone").mockReturnValue(copy);
    vi.spyOn(copy, "json").mockImplementation(async () => {
      parsed.resolve();
      return {};
    });
    const calls: string[] = [];
    vi.stubGlobal("fetch", async (url: string) => {
      calls.push(url);
      return url.endsWith("/me") ? signIn.promise : version;
    });
    new Function(start)();
    await parsed.promise;
    await Promise.resolve();
    expect(calls).not.toContain(library);
    signIn.resolve(new Response("{}", { headers: { "Cadenza-After": "12" } }));
    await window.cadenzaEarly?.answers["/api/v1/version"];
    expect(calls).toContain(library);
  });

  it("asks for the first library page only once when the server offers shared originals", async () => {
    // Separate consuming the early page from catching up once changes are being followed.
    let connected!: () => void;
    const ready = new Promise<void>((resolve) => {
      connected = resolve;
    });
    const sharedRoutes: Routes = {
      "GET /api/v1/events": async () => {
        await ready;
        return { body: { events: [], last: 1 } };
      },
      ...routes,
      "GET /api/v1/version": () => ({
        body: { server: "1.0.0", api: 1, mode: "public", setup_needed: false, features: ["give", "share"] },
      }),
    };
    const { page, services, f } = open(fakeFetch(sharedRoutes), sharedRoutes);
    renderWith(<App />, services);
    expect(await screen.findByRole("link", { name: /^Early plan/ })).toBeTruthy();
    const lists = [...asked(page), ...asked(f)].filter((url) => url.startsWith("/api/v1/library?"));
    expect(lists, lists.join(", ")).toHaveLength(1);
    expect(asked(page)).toContain(`${library}&originals=true`);
    connected();
    await waitFor(() => expect(f.of("GET", "/api/v1/library")).toHaveLength(1));
  });

  it("asks for waiting devices alongside the Local library and uses the answer once", async () => {
    const devices = "/api/v1/trusted-devices/requests";
    const local: Routes = {
      ...routes,
      "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "local", features: ["share"] } }),
      [`GET ${devices}`]: () => ({ body: { requests: [] } }),
    };
    const { page, services, f } = open(fakeFetch(local), local);
    await window.cadenzaEarly?.answers["/api/v1/version"];
    expect(asked(page)).toContain(devices);
    renderWith(<App />, services);
    expect(await screen.findByRole("link", { name: /^Early plan/ })).toBeTruthy();
    expect(asked(f)).not.toContain(devices);
    expect(window.cadenzaEarly?.answers).toEqual({});
  });

  it("leaves the list to the app when the address has a search, and beside an artifact", () => {
    for (const at of ["/?q=plan", "/a/t1"]) {
      history.replaceState(null, "", at);
      expect(asked(open().page)).toEqual(["/api/v1/me", "/api/v1/version"]);
    }
  });

  it("has no list where nobody signed in", () => {
    localStorage.removeItem("cadenza.signedIn");
    expect(asked(open().page)).toEqual(["/api/v1/me", "/api/v1/version"]);
  });

  it.each([
    ["the page needs no sign-in", "/signin", false],
    ["storage is blocked", "/", true],
  ])("is nothing when %s", (_, at, blocked) => {
    history.replaceState(null, "", at);
    if (blocked)
      vi.stubGlobal("localStorage", {
        getItem: () => {
          throw new Error("blocked");
        },
      });
    expect(open().page.calls).toEqual([]);
    expect(window.cadenzaEarly).toBeUndefined();
  });

  it("goes to the API that /config.js names, with its cookies", async () => {
    vi.stubGlobal("cadenzaConfig", { apiUrl: "https://api.example.com/" });
    const fetched = vi.fn<typeof fetch>(async () => new Response("{}"));
    vi.stubGlobal("fetch", fetched);
    new Function(start)();
    await window.cadenzaEarly?.answers["https://api.example.com/api/v1/version"];
    expect(fetched.mock.calls.map(([url]) => url)).toContain(`https://api.example.com${library}`);
    for (const [, init] of fetched.mock.calls) expect(init?.credentials).toBe("include");
  });
});

describe("an early answer is asked for again", () => {
  it("when somebody else signed in meanwhile", async () => {
    const { services, f } = open();
    localStorage.setItem("cadenza.signedIn", "b");
    renderWith(<App />, services);
    expect(await screen.findByRole("link", { name: /^Early plan/ })).toBeTruthy();
    expect(asked(f)).toEqual(expect.arrayContaining(["/api/v1/me", "/api/v1/version", library]));
  });

  it("when it is old, and never used twice", async () => {
    const { services, f } = open();
    await services.client.call("me");
    expect(f.calls).toHaveLength(0);
    await services.client.call("me");
    expect(asked(f)).toEqual(["/api/v1/me"]);
    const now = performance.now();
    vi.spyOn(performance, "now").mockReturnValue(now + 20_001);
    await services.client.call("version");
    expect(asked(f)).toEqual(["/api/v1/me", "/api/v1/version"]);
  });
});

it("the app shows the sign-in page when the early answers say that the sign-in is over", async () => {
  const over = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };
  const gone: Routes = { ...routes, "GET /api/v1/me": () => over, "GET /api/v1/library": () => over };
  const app: Routes = { ...gone, "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }) };
  const { services } = open(fakeFetch(gone), app);
  renderWith(<App />, services);
  expect(await screen.findByLabelText(/password/i)).toBeTruthy();
  expect(localStorage.getItem("cadenza.signedIn")).toBeNull();
});

it("the app opens what it kept when the early requests found no server", async () => {
  vi.stubGlobal("fetch", () => Promise.reject(new TypeError("offline")));
  new Function(start)();
  const { services } = makeServices(routes);
  renderWith(<App />, services);
  expect(await screen.findByRole("heading", { name: /^Library/ })).toBeTruthy();
  await waitFor(() => expect(window.cadenzaEarly?.answers).toEqual({}));
});

it("follows the grouping another tab chose after the library opened", async () => {
  const { services } = open();
  renderWith(<App />, services);
  await screen.findByRole("link", { name: /^Early plan/ });
  localStorage.setItem(groupByPref.key, "author");
  act(() => void window.dispatchEvent(new StorageEvent("storage", { key: groupByPref.key, storageArea: localStorage })));
  expect(services.library.getState().groupBy).toBe("author");
  // The rows can show before React finishes the first paint and the grouping menu replaces its placeholder.
  await act(() => new Promise<void>((resolve) => afterFirstScreen(resolve)));
  expect(await screen.findByRole("button", { name: "Group by: Author" })).toBeTruthy();
});

it("asks for drawing rows even when the library is read before the app starts", async () => {
  const { page } = open(fakeFetch({ ...routes, "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }) }));
  await window.cadenzaEarly?.answers["/api/v1/version"];
  expect(page.of("GET", "/api/v1/library")[0]?.headers["Cadenza-App-Shows"]).toBe("drawings");
});

it("asks for template pages on first load and when reading an artifact", async () => {
  const extra = {
    ...routes,
    "GET /api/v1/version": () => ({ body: { features: ["templates", "drawings"] } }),
    "GET /api/v1/threads/t1": () => ({ body: { posts: [] } }),
  };
  const { page, services, f } = open(fakeFetch(extra), extra);
  await services.client.call("version");
  expect(page.of("GET", "/api/v1/library")[0]?.headers["Cadenza-App-Shows"]).toBe("drawings,templates");
  await services.client.call("thread-view", { params: { id: "t1" } });
  expect(f.of("GET", "/api/v1/threads/t1")[0]?.headers["Cadenza-App-Shows"]).toContain("templates");
});

it("the page says the app's own words when the app can't load", () => {
  for (const words of [S.app.away, S.app.needsReload, S.app.reload]) expect(start).toContain(`"${words}"`);
});
