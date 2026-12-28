import { expect, it } from "vitest";
import { createClient } from "./everyCall.ts";

it("leaves trace ids to the server even when requests share a signal", async () => {
  const sent: boolean[] = [];
  const client = createClient({
    fetch: async (_, init) => {
      sent.push(new Headers(init?.headers).has("traceparent"));
      return Response.json({});
    },
  });
  const signal = new AbortController().signal;
  await client.call("me", { signal });
  await client.call("threads", { signal });
  expect(sent).toEqual([false, false]);
});
