import { expect, it, vi } from "vitest";

/** The modules as a page has them that has just opened: no later file has loaded. */
async function newPage() {
  vi.resetModules();
  const { createClient, endpointOf } = await import("@cadenza/app-transport/startClient");
  const { untilLoaded } = await import("./staleChunks.ts");
  return { createClient, endpointOf, untilLoaded };
}

it("a later file has the addresses of its calls the first time it is there", async () => {
  const { createClient, endpointOf, untilLoaded } = await newPage();
  expect(endpointOf("library").path).toBe("/api/v1/library");
  expect(endpointOf("artifact-rename")).toBeUndefined();
  const asked: string[] = [];
  const answer: typeof fetch = async (input) => {
    asked.push(new Request(input).url);
    return new Response("{}");
  };
  const client = createClient({ baseUrl: "https://home.example", fetch: answer });
  const screen = await untilLoaded(async () => ({ open: () => client.call("sharing", { params: { id: "a_1" } }) }));
  await screen.open();
  expect(asked).toEqual(["https://home.example/api/v1/artifacts/a_1/sharing"]);
});

it("a later file reads and sends every digit of a number the first time it is there", async () => {
  const { createClient, untilLoaded } = await newPage();
  const data = `{"posts":[{"data":{"n":12345678901234567890}}]}`;
  const sent: unknown[] = [];
  const answer: typeof fetch = async (_, init) => {
    if (init?.method !== "GET") sent.push(init?.body);
    return new Response(data);
  };
  // As in the app: the client is there before any later file.
  const client = createClient({ fetch: answer, csrf: () => "value" });
  const screen = await untilLoaded(async () => ({
    copy: async () => {
      const view: unknown = await client.call("thread-view", { params: { id: "a_1" } });
      await client.call("page-preview", { body: { template: "t", data: view as object } });
    },
  }));
  await screen.copy();
  expect(sent).toEqual([`{"template":"t","data":${data}}`]);
});

it("a file that can't load says why, not that the calls are missing", async () => {
  const { untilLoaded } = await newPage();
  await expect(untilLoaded(() => Promise.reject(new Error("broken")))).rejects.toThrow("broken");
});
