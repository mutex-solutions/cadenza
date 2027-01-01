import { expect, it } from "vitest";
import { createClient } from "./everyCall.ts";

/** Reads an answer and sends what was read back, unchanged: gives the text that left. */
async function thereAndBack(data: string): Promise<string> {
  let sent = "";
  const fetch = (async (_: unknown, init: RequestInit) => {
    if (init.method === "GET") return new Response(data);
    sent = init.body as string;
    return new Response("{}");
  }) as typeof globalThis.fetch;
  const c = createClient({ fetch, csrf: () => "value" });
  const read: unknown = await c.call("thread-view", { params: { id: "t_1" } });
  // A form is kept in the browser meanwhile.
  await c.call("page-preview", { body: { template: "t", data: JSON.parse(JSON.stringify(read)) as object } });
  return sent.slice(`{"template":"t","data":`.length, -1);
}

it.each([
  "9007199254740993",
  "-12345678901234567890",
  "0.12345678901234567891",
  "1234567.89012345678",
  "1e400",
  "1E-400",
  "-0",
  "12345678901234567890e2",
])("the number %s goes back to the server as it came", async (n) => {
  for (const data of [`{"a":${n}}`, `{"a":[${n},1,${n}],"b":{"c":"${n}","${n}":"\\"${n}"}}`]) expect(await thereAndBack(data)).toBe(data);
});

it.each([
  `{"a":[0,-1.5,1000000,9007199254740991,0.1,0.30000000000000004,123456789.1234567]}`,
  String.raw`{"a":"[1e400, -0,12345678901234567890]","b":"\\\\","c":"\\\" 12345678901234567890","d":1}`,
])("leaves everything else alone: %s", async (data) => {
  expect(await thereAndBack(data)).toBe(data);
});

it("takes nothing for an answer that is no JSON", async () => {
  for (const data of [
    `{"a":01234567890123456789}`,
    `{"a":1.2.34567890123456789}`,
    `{"a":12345678901234567890`,
    `{"a":"12345678901234567890`,
  ])
    await expect(thereAndBack(data)).rejects.toThrow();
});
