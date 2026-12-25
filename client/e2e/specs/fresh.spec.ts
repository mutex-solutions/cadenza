import { expect, test, type Cadenza } from "../src/fixtures.ts";
import { artifacts, ownArtifacts, requests } from "../src/scenario.ts";

// Every test starts with the seed and nothing else. Both of these check that and then change all they can, so on one
// worker the second fails if anything the first did is left.

test.describe.configure({ mode: "default" });

for (const turn of ["first", "second"]) {
  test(`the ${turn} of two tests that change everything starts with the seed`, async ({ cadenza }) => {
    const seeded = [...Object.values(artifacts), ...Object.values(ownArtifacts)].map((a) => a.title).sort();
    expect(await state(cadenza)).toEqual({
      titles: seeded,
      starred: [],
      waiting: requests.length,
      level: 2,
      privateTitles: true,
      keys: [...Object.keys(artifacts)].sort(),
      hostKeys: 1,
    });

    const { client } = cadenza.owner;
    const { ids, own, questions, host } = cadenza.seed;
    await cadenza.seed.post("mine", { session: "s1", title: "Left behind", template: "incident", review: true });
    await client.call("star", { params: { id: ids.a5! } });
    await client.call("thread-status", { params: { id: ids.a6! }, body: { status: "archived" } });
    await client.call("artifact-rename", { params: { id: own.u1! }, body: { title: "Renamed" } });
    await client.call("answer", { params: { id: questions.a3! }, body: { choice: "Keep cron for now" } });
    const asked = await client.call("access-requests");
    for (const r of asked.requests) await client.call("access-request-decide", { params: { id: r.id }, body: { decision: "deny" } });
    await client.call("access-level", { body: { level: 1 } });
    const prefs = await client.call("notification-settings");
    await client.call("notification-settings-set", { body: { ...prefs, private_titles: false } });
    await host!.owner.client.call("host-key-add", { body: { label: "left behind" } });

    const changed = await state(cadenza);
    expect(changed.titles).toContain("Left behind");
    expect(changed.titles).toContain("Renamed");
    expect(changed).toMatchObject({ starred: ["Refunds by country, Q4"], waiting: 0, level: 1, privateTitles: false, hostKeys: 2 });
  });
}

async function state({ owner, seed }: Cadenza) {
  const { client } = owner;
  const { items } = await client.call("library", { query: { limit: 100 } });
  return {
    titles: items.map((i) => i.title).sort(),
    starred: items.filter((i) => i.starred).map((i) => i.title),
    waiting: (await client.call("access-requests")).requests.length,
    level: (await client.call("access")).level,
    privateTitles: (await client.call("notification-settings")).private_titles,
    keys: Object.keys(seed.ids).sort(),
    hostKeys: (await seed.host!.owner.client.call("host-keys")).keys.length,
  };
}
