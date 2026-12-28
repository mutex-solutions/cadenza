import { ApiError, createClient } from "@cadenza/app-transport";
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { afterEach, expect, it, vi } from "vitest";
import { askVersion, heardFeatures, whenHeard } from "../serverFeatures.ts";
import { keyCalls, readKeyRequest, type ReadRequest } from "./calls.ts";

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
  heardFeatures(client, ["agent-keys"]);
  const call = keyCalls(client);
  expect(await call("key-answer", { params: { id: "kr_1" }, body: { sealed: "x", seen_warn: "no" } })).toEqual({ state: "sent" });
  await call("key-helpers");
  const [[url, sent], [list, read]] = fetch.mock.calls as [[string, RequestInit], [string, RequestInit]];
  expect([url, sent.method, sent.body]).toEqual([
    `${baseUrl}/api/v1/key-requests/kr_1/answer`,
    "POST",
    JSON.stringify({ sealed: "x", seen_warn: "no" }),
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
  heardFeatures(client, ["agent-keys"]);
  const call = keyCalls(client);
  await expect(askVersion(client)).rejects.toMatchObject({ status: 404 });
  await expect(call("key-requests")).rejects.toMatchObject({ status: 404 });
  expect(fetch).toHaveBeenCalledTimes(1);
});

it("nothing is sent to a source that is not reached over HTTPS, though it names keys", async () => {
  const plain = "http://192.168.1.20:8080";
  const fetch = vi.fn(async () => answer([]));
  const client = createClient({ baseUrl: plain, token: () => "a-sign-in", fetch });
  heardFeatures(client, ["agent-keys"]);
  await expect(keyCalls(client)("key-requests")).rejects.toMatchObject({ status: 404 });
  expect(fetch).not.toHaveBeenCalled();
});

it("the server the web app came from is held to the same", async () => {
  const fetch = vi.fn(async () => answer({ requests: [] }));
  const client = createClient({ fetch });
  heardFeatures(client, ["agent-keys"]);
  vi.stubGlobal("location", { origin: "http://192.168.1.20:8080" });
  await expect(keyCalls(client)("key-requests")).rejects.toMatchObject({ status: 404 });
  expect(fetch).not.toHaveBeenCalled();
  vi.stubGlobal("location", { origin: baseUrl });
  expect(await keyCalls(client)("key-requests")).toEqual({ requests: [] });
});

it("a 404 asks the source whether it still has keys, and another error doesn't", async () => {
  let status = 409;
  const { client, fetch } = source((path) => (path === "/api/v1/version" ? answer({ features: ["share"] }) : answer(missing, status)));
  heardFeatures(client, ["agent-keys"]);
  const heard = vi.fn();
  whenHeard(client, heard);
  await expect(keyCalls(client)("key-requests")).rejects.toBeInstanceOf(ApiError);
  expect(fetch).toHaveBeenCalledTimes(1);
  status = 404;
  await expect(keyCalls(client)("key-requests")).rejects.toMatchObject({ status: 404 });
  await vi.waitFor(() => expect(heard).toHaveBeenCalledWith(["share"]));
});

/** A screen that asked for kr_1, and what it has of it. */
function reader(client: Parameters<typeof readKeyRequest>[0]) {
  const has: { read: ReadRequest } = { read: {} };
  const change = vi.fn((next: (before: ReadRequest) => ReadRequest) => void (has.read = next(has.read)));
  return { has, change, read: () => readKeyRequest(client, "kr_1", change) };
}

it("a first reading that fails says why, and one that fails later leaves what was read", async () => {
  let status = 409;
  const { client } = source(() => (status === 200 ? answer({ id: "kr_1" }) : answer(missing, status)));
  heardFeatures(client, ["agent-keys"]);
  const { has, change, read } = reader(client);
  read();
  await vi.waitFor(() => expect(has.read).toMatchObject({ id: "kr_1", error: { status: 409 } }));
  status = 200;
  read();
  await vi.waitFor(() => expect(has.read).toEqual({ id: "kr_1", row: { id: "kr_1" } }));
  status = 409;
  read();
  await vi.waitFor(() => expect(change).toHaveBeenCalledTimes(3));
  expect(has.read).toEqual({ id: "kr_1", row: { id: "kr_1" } });
});

it("a request that isn't there any more is told as nothing", async () => {
  const { client } = source((path) => (path === "/api/v1/version" ? answer({ features: ["agent-keys"] }) : answer(missing, 404)));
  heardFeatures(client, ["agent-keys"]);
  const { has, change, read } = reader(client);
  has.read = { id: "kr_1", row: { id: "kr_1" } as KeyRequestRow };
  read();
  await vi.waitFor(() => expect(change).toHaveBeenCalledTimes(1));
  expect(has.read).toEqual({ id: "kr_1" });
});

it.each([200, 404, 409])("a screen that is gone hears nothing of an answer %s", async (status) => {
  const { client, fetch } = source(() => answer(status === 200 ? { id: "kr_1" } : missing, status));
  heardFeatures(client, ["agent-keys"]);
  const { change, read } = reader(client);
  read()();
  await vi.waitFor(() => expect(fetch).toHaveBeenCalled());
  await new Promise((done) => setTimeout(done));
  expect(change).not.toHaveBeenCalled();
});
