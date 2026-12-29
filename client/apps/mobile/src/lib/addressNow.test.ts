import { expect, it } from "vitest";
import { addressNow, isItsHttps } from "./addressNow";

const SERVER = { server: "0.3.20", api: 1, mode: "local" };

/** The web: each host sends on to another, or answers with what is given. Every request must come without a key. */
function web(hosts: Record<string, string | object | ((at: URL) => Response)>) {
  const asked: string[] = [];
  const doFetch = (async (input, init) => {
    expect(new Headers(init?.headers).has("Authorization")).toBe(false);
    expect(init?.body).toBeUndefined();
    const at = new URL(String(input));
    asked.push(at.href);
    const answer = hosts[at.origin];
    if (answer === undefined) throw new TypeError("no network, or no valid certificate");
    if (typeof answer === "string") return new Response(null, { status: 301, headers: { location: answer.replace("*", at.pathname) } });
    if (typeof answer === "function") return answer(at);
    return answer instanceof Response ? answer : Response.json(answer);
  }) as typeof fetch;
  return { asked, doFetch };
}

it.each([
  ["Caddy", "http://nas.local", "https://nas.local*", "https://nas.local"],
  ["https on another port", "http://nas.local:8080", "https://nas.local:8443*", "https://nas.local:8443"],
  ["a full Tailscale name", "http://nas", "https://nas.tail1.ts.net*", "https://nas.tail1.ts.net"],
  ["a server in a folder", "http://nas.local/cadenza", "https://nas.local*", "https://nas.local/cadenza"],
  ["a server put into a folder", "https://old.example", "https://new.example/notes*", "https://new.example/notes"],
])("finds the server behind %s", async (_name, url, to, now) => {
  const { doFetch } = web({ [new URL(url).origin]: to, [new URL(now).origin]: SERVER });
  expect(await addressNow(url, doFetch)).toBe(now);
});

it.each([
  ["http://nas.local:8080", "https://nas.local:8443/", "https://nas.local:8443"],
  ["https://old.example", "https://new.example/notes/", "https://new.example/notes"],
])("finds the server whose old address at %s names only its first page, %s", async (url, page, now) => {
  // The web app's page answers there, and the server beside it.
  const there = (at: URL) => (at.href === page ? new Response("<html>Cadenza</html>") : Response.json(SERVER));
  const { doFetch, asked } = web({ [new URL(url).origin]: page, [new URL(now).origin]: there });
  expect(await addressNow(url, doFetch)).toBe(now);
  expect(asked.at(-1)).toBe(`${now}/api/v1/version`);
});

it("goes along several addresses", async () => {
  const { doFetch } = web({ "http://a.local": "https://a.local*", "https://a.local": "https://b.example*", "https://b.example": SERVER });
  expect(await addressNow("http://a.local", doFetch)).toBe("https://b.example");
});

it.each([
  ["a Wi-Fi's sign-in page", new Response("<html>Welcome to our hotel</html>")],
  ["its page at the same path", { ok: true }],
  ["a failing gateway", Response.json(SERVER, { status: 502 })],
])("finds nothing at %s", async (_name, answer) => {
  const { doFetch } = web({ "http://nas.local": "https://portal.example*", "https://portal.example": answer });
  expect(await addressNow("http://nas.local", doFetch)).toBeUndefined();
});

it("finds nothing where another path answers, the certificate is bad, or https would end", async () => {
  // What a page at another path says counts for nothing: only the server beside it would.
  const page = (at: URL) => (at.pathname === "/" ? Response.json(SERVER) : new Response("", { status: 404 }));
  expect(
    await addressNow("http://a.local", web({ "http://a.local": "https://b.example/", "https://b.example": page }).doFetch),
  ).toBeUndefined();
  expect(await addressNow("http://a.local", web({ "http://a.local": "https://a.local*" }).doFetch)).toBeUndefined();
  const down = web({ "https://a.local": "http://a.local*", "http://a.local": SERVER });
  expect(await addressNow("https://a.local", down.doFetch)).toBeUndefined();
  expect(down.asked).toEqual(["https://a.local/api/v1/version"]);
});

it("knows https on the same host from every other address", () => {
  expect(isItsHttps("http://nas.local:8080", "https://nas.local:8443")).toBe(true);
  for (const [a, b] of [
    ["http://nas", "https://nas.tail1.ts.net"],
    ["https://nas.local", "https://nas.local:8443"],
    ["http://nas.local", "http://nas.local:81"],
  ] as const)
    expect(isItsHttps(a, b)).toBe(false);
});
