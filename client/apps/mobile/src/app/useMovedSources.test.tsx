// A server that sends the app to another address: the source, its sign-in, its words and its files stay.
import { afterEach, expect, it, jest } from "@jest/globals";
import { act, renderHook, waitFor } from "@testing-library/react-native";
import type { Source } from "@cadenza/app-state";
import { createSourceStore } from "../lib/sourceStore";
import { accountKey, tokenKey, unsentKey } from "../lib/storeKeys";
import { fakeDisk } from "../test/disk";
import { useSources } from "./useSources";

jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.9.3" }));

afterEach(() => {
  jest.restoreAllMocks();
});

const VERSION = { server: "0.3.20", api: 1, mode: "public", min_app_version: "0.1.0" };
const src = (url: string, name = "Nas"): Source => ({ id: new URL(url).host, name, url, addedAt: 0 });
const cleanups: (() => void)[] = [];
afterEach(() => cleanups.splice(0).forEach((f) => f()));

/** Hosts by origin: where each sends on to, or the server whose account answers there. "portal" is a Wi-Fi's page. */
type Web = Record<string, { to: string } | { owner: string } | "portal">;

/** The phone with these sources, signed in to each as "ana", on this web. keyed: each address that was sent a key. */
async function phone(list: Source[], web: Web, account = "o_ana") {
  const keyed: string[] = [];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const at = new URL(String(input));
    const bearer = new Headers(init?.headers).get("Authorization");
    if (bearer) keyed.push(`${at.origin} ${bearer.replace("Bearer ", "")}`);
    const here = web[at.origin];
    if (!here) throw new TypeError("no network");
    if (here === "portal") return new Response("<html>Hotel</html>");
    if ("to" in here) return new Response(null, { status: 301, headers: { location: here.to + at.pathname + at.search } });
    const path = at.pathname.replace("/api/v1/", "");
    if (path === "version") return Response.json(VERSION);
    if (path === "me") return Response.json({ owner_id: here.owner });
    if (path === "library") return Response.json({ items: [] });
    if (path === "machines") return Response.json({ machines: [] });
    if (path === "threads") return Response.json({ threads: [] });
    if (path === "events") return Response.json({ events: [], last: 1 });
    return Response.json({});
  });
  const data = new Map<string, string>();
  const secure = {
    getItemAsync: async (k: string) => data.get(k) ?? null,
    setItemAsync: async (k: string, v: string) => void data.set(k, v),
    deleteItemAsync: async (k: string) => void data.delete(k),
  };
  const store = createSourceStore(secure);
  await store.saveSources(list);
  const disks = new Map(list.map((s) => [s.id, fakeDisk({ "a_1.json": "{}" })]));
  for (const { id } of list) {
    data.set(tokenKey(id), JSON.stringify({ kind: "password", token: "ana" }));
    data.set(accountKey(id), account);
    data.set(unsentKey(id), "words");
  }
  const diskOf = (id: string) => disks.get(id) ?? disks.set(id, fakeDisk()).get(id)!;
  const { result } = await renderHook(() => useSources(store, diskOf));
  await waitFor(() => expect(result.current.list).toHaveLength(list.length));
  const first = result.current.conns;
  cleanups.push(() => [first, result.current.conns].forEach((all) => Object.values(all).forEach((c) => c.sync.stop())));
  return { result, data, keyed, first, disks, web, saved: async () => (await createSourceStore(secure).load()).sources };
}
const settle = () => act(async () => new Promise((r) => setTimeout(r, 20)));

it.each([
  ["http://nas.local", "https://nas.local"],
  ["http://nas.local:8080", "https://nas.local:8443"],
])("goes from %s to %s by itself, and everything stays", async (from, to) => {
  const p = await phone([src(from)], { [from]: { to }, [to]: { owner: "o_ana" } });
  await waitFor(() => expect(p.result.current.list?.[0]?.url).toBe(to));
  const { id } = src(from);
  expect(p.result.current.list).toEqual([expect.objectContaining({ id, name: "Nas", url: to })]);
  expect(p.result.current.isSignedIn(id)).toBe(true);
  expect(p.result.current.movedTo).toEqual({});
  expect(p.data.get(unsentKey(id))).toBe("words");
  expect(p.disks.get(id)!.files.has("a_1.json")).toBe(true);
  expect(await p.saved()).toEqual(p.result.current.list);
  // What a page opened before still sends goes there as well, and nothing more to the address without https.
  p.keyed.length = 0;
  await act(async () => void (await p.first[id]!.client.call("me")));
  expect(p.keyed).toContain(`${to} ana`);
  expect(p.keyed.filter((k) => k.startsWith("http:"))).toEqual([]);
});

it("says where a server moved to another host, and sends no key there", async () => {
  const from = src("https://old.example");
  const p = await phone([from], {
    "https://old.example": { to: "https://notes.example.com" },
    "https://notes.example.com": { owner: "o_ana" },
  });
  await waitFor(() => expect(p.result.current.movedTo).toEqual({ "old.example": "https://notes.example.com" }));
  await settle();
  expect(p.result.current.list).toEqual([from]);
  expect(p.keyed.filter((k) => k.startsWith("https://notes"))).toEqual([]);
});

it("moves the source along once the same account signed in at the new address", async () => {
  const from = src("https://old.example");
  const p = await phone([from], {
    "https://old.example": { to: "https://notes.example.com" },
    "https://notes.example.com": { owner: "o_ana" },
  });
  await waitFor(() => expect(p.result.current.movedTo).not.toEqual({}));
  await act(async () => void (await p.result.current.add("https://notes.example.com", { kind: "password", token: "new" }, from.url)));
  expect(p.result.current.list).toEqual([{ ...from, url: "https://notes.example.com", addedAs: from.url }]);
  expect(p.data.get(unsentKey(from.id))).toBe("words");
  expect(p.disks.get(from.id)!.files.has("a_1.json")).toBe(true);
  expect(await p.saved()).toEqual(p.result.current.list);
  await waitFor(() => expect(p.result.current.movedTo).toEqual({}));
});

it("leaves the source and its words alone when another account is at the new address", async () => {
  const from = src("https://old.example");
  const p = await phone([from], {
    "https://old.example": { to: "https://notes.example.com" },
    "https://notes.example.com": { owner: "o_ben" },
  });
  await act(async () => void (await p.result.current.add("https://notes.example.com", { kind: "password", token: "ben" }, from.url)));
  expect(p.result.current.list?.map((s) => s.url)).toEqual([from.url, "https://notes.example.com"]);
  expect(p.data.get(unsentKey(from.id))).toBe("words");
  expect(p.disks.get(from.id)!.files.has("a_1.json")).toBe(true);
  expect(p.keyed.filter((k) => k === "https://notes.example.com ana")).toEqual([]);
});

it("another server at the address one moved away from is a source of its own", async () => {
  const moved: Source = { ...src("https://old.example"), url: "https://notes.example.com", addedAs: "https://old.example" };
  const p = await phone([moved], { "https://old.example": { owner: "o_ben" }, "https://notes.example.com": { owner: "o_ana" } });
  await act(async () => void (await p.result.current.add("https://old.example", { kind: "password", token: "ben" })));
  expect(p.result.current.list?.map((s) => [s.id, s.url])).toEqual([
    ["old.example", "https://notes.example.com"],
    ["old.example.2", "https://old.example"],
  ]);
  expect(p.keyed.filter((k) => k === "https://notes.example.com ben")).toEqual([]);
});

// Whoever sets a server up has the same account id on every server, and whoever shares with an account knows its id.
it.each([
  ["o_owner", undefined],
  ["o_owner", "https://old.example"],
  ["o_ana", undefined],
  ["o_ana", "https://old.example"],
])("a server that names the account %s where another one was is not that one: asked at %s", async (owner, asked) => {
  const moved: Source = { ...src("https://old.example"), url: "https://notes.example.com", addedAs: "https://old.example" };
  const to = asked ? "https://new.example" : "https://old.example";
  const web: Web = { "https://notes.example.com": { owner }, "https://old.example": asked ? { to } : { owner } };
  const p = await phone([moved], { ...web, ...(asked ? { [to]: { owner } } : {}) }, owner);
  await act(async () => void (await p.result.current.add(to, { kind: "password", token: "ben" }, asked)));
  await settle();
  expect(p.result.current.list?.map((s) => s.url)).toEqual(["https://notes.example.com", to]);
  expect(p.data.get(unsentKey(moved.id))).toBe("words");
  expect(p.disks.get(moved.id)!.files.has("a_1.json")).toBe(true);
  // The key of the one that moved went to the address it has now, and nowhere else.
  expect(p.keyed.filter((k) => k.endsWith(" ana") && !k.startsWith("https://notes.example.com "))).toEqual([]);
  expect(JSON.parse(p.data.get(tokenKey(moved.id))!)).toEqual({ kind: "password", token: "ana" });
});

it("an address without https does not speak for a server that has it", async () => {
  const from = src("https://nas.local");
  const to = "https://other.example";
  const p = await phone([from], { "https://nas.local": { owner: "o_ana" }, "http://nas.local": { to }, [to]: { owner: "o_ana" } });
  await act(async () => void (await p.result.current.add(to, { kind: "password", token: "ben" }, "http://nas.local")));
  await settle();
  expect(p.result.current.list?.map((s) => s.url)).toEqual([from.url, to]);
  expect(p.data.get(unsentKey(from.id))).toBe("words");
  expect(p.keyed.filter((k) => k.endsWith(" ana") && !k.startsWith("https://nas.local "))).toEqual([]);
});

it.each(["http://nas.local", "https://nas.local"])("a server without https moves along when %s sends on", async (asked) => {
  const from = src("http://nas.local");
  const to = "https://other.example";
  const p = await phone([from], { "http://nas.local": { owner: "o_ana" }, [to]: { owner: "o_ana" }, [asked]: { to } });
  await act(async () => void (await p.result.current.add(to, { kind: "password", token: "new" }, asked)));
  expect(p.result.current.list).toEqual([{ ...from, url: to, addedAs: from.url }]);
  expect(p.data.get(unsentKey(from.id))).toBe("words");
});

it("the server somebody set up moves along when it says where it is now", async () => {
  const from = src("https://old.example");
  const to = "https://notes.example.com";
  const p = await phone([from], { "https://old.example": { to }, [to]: { owner: "o_owner" } }, "o_owner");
  await waitFor(() => expect(p.result.current.movedTo).not.toEqual({}));
  await act(async () => void (await p.result.current.add(to, { kind: "password", token: "new" }, from.url)));
  expect(p.result.current.list).toEqual([{ ...from, url: to, addedAs: from.url }]);
  expect(p.data.get(unsentKey(from.id))).toBe("words");
});

it("says nothing of a move to an address that is another source here already", async () => {
  const [from, there] = [src("https://old.example"), src("https://notes.example.com", "Notes")];
  const p = await phone([from, there], {
    "https://old.example": { to: "https://notes.example.com" },
    "https://notes.example.com": { owner: "o_ana" },
  });
  await waitFor(() => expect(p.result.current.library.getState().libs[0]?.reachable).toBe(false));
  await settle();
  expect(p.result.current.movedTo).toEqual({});
  expect(p.result.current.list).toEqual([from, there]);
});

it("takes a Wi-Fi's sign-in page for no move", async () => {
  const from = src("http://nas.local");
  const p = await phone([from], { "http://nas.local": { to: "https://portal.example" }, "https://portal.example": "portal" });
  await waitFor(() => expect(p.result.current.library.getState().libs[0]?.reachable).toBe(false));
  await settle();
  expect(p.result.current.movedTo).toEqual({});
  expect(p.result.current.list).toEqual([from]);
  expect(p.result.current.isSignedIn(from.id)).toBe(true);
  expect(p.keyed.filter((k) => k.startsWith("https://portal"))).toEqual([]);
});

it("of two servers only the one that moved changes", async () => {
  const [a, b] = [src("http://nas.local"), src("https://work.example", "Work")];
  const p = await phone([a, b], {
    "http://nas.local": { to: "https://nas.local" },
    "https://nas.local": { owner: "o_ana" },
    "https://work.example": { owner: "o_ana" },
  });
  const before = p.first[b.id];
  await waitFor(() => expect(p.result.current.list?.find((s) => s.id === a.id)?.url).toBe("https://nas.local"));
  await settle();
  expect(p.result.current.conns[b.id]).toBe(before);
  expect(p.result.current.movedTo).toEqual({});
});

it("takes the notice back once the server answers at its own address again", async () => {
  const from = src("https://old.example");
  const p = await phone([from], {
    "https://old.example": { to: "https://notes.example.com" },
    "https://notes.example.com": { owner: "o_ana" },
  });
  await waitFor(() => expect(p.result.current.movedTo).not.toEqual({}));
  p.web["https://old.example"] = { owner: "o_ana" };
  await act(async () => void (await p.result.current.conns[from.id]!.client.call("me")));
  await waitFor(() => expect(p.result.current.movedTo).toEqual({}));
});
