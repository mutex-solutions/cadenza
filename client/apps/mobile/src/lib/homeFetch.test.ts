import { expect, it } from "vitest";
import { homeFetch } from "./homeFetch";

/** The web: the answer of each address that sends on, as [status, where]; every other one says ok. */
function web(to: Record<string, [number, string]>) {
  const asked: string[] = [];
  const fetch = homeFetch(async (at, init) => {
    expect(init?.redirect).toBe("manual");
    asked.push(`${init?.method ?? "GET"} ${String(at)} ${String(init?.body ?? "-")}`);
    const next = to[String(at)];
    return next ? new Response(null, { status: next[0], headers: { location: next[1] } }) : new Response("ok");
  });
  return { asked, fetch };
}
const POST = { method: "POST", body: "key" };

it.each([
  ["https://home.example/t", "https://other.example/t"],
  ["https://home.example/t", "https://home.example:8443/t"],
  ["https://home.example/t", "http://home.example/t"],
  ["http://home.example:7380/t", "https://home.example/t"],
  ["http://home.example/t", "https://other.example/t"],
])("sends nothing on from %s to %s", async (from, to) => {
  for (const status of [301, 302, 303, 307, 308]) {
    const { asked, fetch } = web({ [from]: [status, to] });
    await expect(fetch(from, POST)).rejects.toThrow();
    expect(asked).toEqual([`POST ${from} key`]);
  }
});

it("goes on within the source, and to https on the same name", async () => {
  const { asked, fetch } = web({ "http://home.example/t": [308, "https://home.example/t"], "https://home.example/t": [307, "/v2/t"] });
  expect(await (await fetch("http://home.example/t", POST)).text()).toBe("ok");
  expect(asked).toEqual(["POST http://home.example/t key", "POST https://home.example/t key", "POST https://home.example/v2/t key"]);
});

it("asks for a plain reading where a browser would, and stops in a circle", async () => {
  const { asked, fetch } = web({ "https://home.example/t": [302, "/done"], "https://home.example/c": [307, "/c"] });
  await fetch("https://home.example/t", POST);
  expect(asked.at(-1)).toBe("GET https://home.example/done -");
  await expect(fetch("https://home.example/c")).rejects.toThrow();
});
