import { ApiError, createClient } from "@cadenza/app-transport";
import { afterEach, expect, it, vi } from "vitest";
import { askVersion, heardFeatures, whenHeard } from "../serverFeatures.ts";
import { keyCalls } from "./calls.ts";

const baseUrl = "https://cadenza.example.com";
const answer = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const missing = { error: { kind: "not_found", message: "no such API call" } };

function source(reply: (path: string) => Response) {
  const fetch = vi.fn(async (input: RequestInfo | URL, _init?: RequestInit) => reply(String(input).slice(baseUrl.length)));
  return { client: createClient({ baseUrl, token: () => "a-sign-in", fetch }), fetch };
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("calls about keys go out as every other call, with their ids in place and the sign-in", async () => {
  const { client, fetch } = source(() => answer({ state: "sent" }));
  heardFeatures(client, ["agent-keys-v2"]);
  const call = keyCalls(client);
  expect(await call("key-answer", { params: { id: "kr_1" }, body: { sealed: "x", duration: 0 } })).toEqual({ state: "sent" });
  await call("key-helpers");
  const [[url, sent], [list, read]] = fetch.mock.calls as [[string, RequestInit], [string, RequestInit]];
  expect([url, sent.method, sent.body]).toEqual([
    `${baseUrl}/api/v1/key-requests/kr_1/answer`,
    "POST",
    JSON.stringify({ sealed: "x", duration: 0 }),
  ]);
  expect(sent.headers).toMatchObject({ Authorization: "Bearer a-sign-in", "Content-Type": "application/json" });
  expect([list, read.method]).toEqual([`${baseUrl}/api/v1/key-helpers`, "GET"]);
});

it("nothing is sent to a source that doesn't name keys", async () => {
  const { client, fetch } = source(() => answer({}));
  await expect(keyCalls(client)("key-requests")).rejects.toMatchObject({ status: 404 });
  heardFeatures(client, ["share"]);
  await expect(keyCalls(client)("key-requests")).rejects.toMatchObject({ status: 404 });
  expect(fetch).not.toHaveBeenCalled();
});

it("a failed version check withdraws an earlier yes for calls too", async () => {
  const { client, fetch } = source((path) => (path === "/api/v1/version" ? answer(missing, 404) : answer({ requests: [] })));
  heardFeatures(client, ["agent-keys-v2"]);
  const call = keyCalls(client);
  await expect(askVersion(client)).rejects.toMatchObject({ status: 404 });
  // It is asked once more. Without an answer nobody knows whether the request is there, so it isn't said to be gone.
  await expect(call("key-requests")).rejects.toMatchObject({ status: 0, neverSent: true });
  expect(fetch.mock.calls.map(([url]) => String(url).slice(baseUrl.length))).toEqual(["/api/v1/version", "/api/v1/version"]);
});

it("after a failed version check the next call asks again and goes out", async () => {
  let down = true;
  const { client } = source((path) =>
    path !== "/api/v1/version" ? answer({ requests: [] }) : down ? answer(missing, 502) : answer({ features: ["agent-keys-v2"] }),
  );
  heardFeatures(client, ["agent-keys-v2"]);
  await expect(askVersion(client)).rejects.toBeInstanceOf(ApiError);
  down = false;
  expect(await keyCalls(client)("key-requests")).toEqual({ requests: [] });
});

it("nothing is sent to a source that is not reached over HTTPS, though it names keys", async () => {
  const plain = "http://192.168.1.20:8080";
  const fetch = vi.fn(async () => answer([]));
  const client = createClient({ baseUrl: plain, token: () => "a-sign-in", fetch });
  heardFeatures(client, ["agent-keys-v2"]);
  await expect(keyCalls(client)("key-requests")).rejects.toMatchObject({ status: 404 });
  expect(fetch).not.toHaveBeenCalled();
});

it("the server the web app came from is held to the same", async () => {
  const fetch = vi.fn(async () => answer({ requests: [] }));
  const client = createClient({ fetch });
  heardFeatures(client, ["agent-keys-v2"]);
  vi.stubGlobal("location", { origin: "http://192.168.1.20:8080" });
  await expect(keyCalls(client)("key-requests")).rejects.toMatchObject({ status: 404 });
  expect(fetch).not.toHaveBeenCalled();
  vi.stubGlobal("location", { origin: baseUrl });
  expect(await keyCalls(client)("key-requests")).toEqual({ requests: [] });
});

it("a 404 asks the source whether it still has keys, and another error doesn't", async () => {
  let status = 409;
  const { client, fetch } = source((path) => (path === "/api/v1/version" ? answer({ features: ["share"] }) : answer(missing, status)));
  heardFeatures(client, ["agent-keys-v2"]);
  const heard = vi.fn();
  whenHeard(client, heard);
  await expect(keyCalls(client)("key-requests")).rejects.toBeInstanceOf(ApiError);
  expect(fetch).toHaveBeenCalledTimes(1);
  status = 404;
  await expect(keyCalls(client)("key-requests")).rejects.toMatchObject({ status: 404 });
  await vi.waitFor(() => expect(heard).toHaveBeenCalledWith(["share"]));
});
