import { expect, test } from "./fixtures.ts";
import { joined, serverOnly, upcoming } from "./next.ts";

test("no case waits for a part this server already has", async ({ cadenza }) => {
  const { features = [] } = await cadenza.owner.client.call("version");
  const forgotten = upcoming.filter((part) => features.includes(part) && !joined(part) && !serverOnly.includes(part));
  expect(forgotten, "add these to the list in next.ts, so that their cases run").toEqual([]);
});
