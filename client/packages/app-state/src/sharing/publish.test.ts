import { ApiError, type Client } from "@cadenza/app-transport";
import type { ShareHost } from "@cadenza/app-transport/api";
import { describe, expect, it, vi } from "vitest";
import { choicesLine, endsAfter, Publisher, publishPlaces, type PageChoices } from "./publish.ts";

const choices: PageChoices = { hostId: "h1", name: "", days: 0, sync: false };
const lost = new ApiError("offline", "no answer", 0);

function publisher(call: ReturnType<typeof vi.fn>) {
  const bodies = () => call.mock.calls.filter((c) => c[0] === "copy-publish").map((c) => c[1].body);
  return { p: new Publisher({ call } as unknown as Pick<Client, "call">), bodies };
}

describe("Publisher", () => {
  it("asks for the same page again after a lost answer, and for another one at the next press", async () => {
    const call = vi.fn().mockRejectedValueOnce(lost).mockResolvedValue({ id: "sc1" });
    const { p, bodies } = publisher(call);
    await expect(p.publish("t_1", choices, 2)).rejects.toBe(lost);
    await p.publish("t_1", choices, 2);
    await p.publish("t_1", choices, 2);
    const [first, again, next] = bodies().map((b) => b.send_id);
    expect(first).toMatch(/^[A-Za-z0-9_-]{8,64}$/);
    expect(again).toBe(first);
    expect(next).not.toBe(first);
  });

  it("makes another page when the choices or the version changed in between", async () => {
    const call = vi.fn().mockRejectedValue(lost);
    const { p, bodies } = publisher(call);
    for (const [c, version] of [
      [choices, 2],
      [{ ...choices, days: 7 }, 2],
      [{ ...choices, days: 7 }, 3],
    ] as const)
      await p.publish("t_1", c, version).catch(() => undefined);
    expect(new Set(bodies().map((b) => b.send_id)).size).toBe(3);
  });

  it("makes a page of its own once the first was removed", async () => {
    const call = vi.fn().mockRejectedValue(new ApiError("not_found", "published and then removed", 404));
    const { p, bodies } = publisher(call);
    await p.publish("t_1", choices).catch(() => undefined);
    await p.publish("t_1", choices).catch(() => undefined);
    expect(bodies()[0].send_id).not.toBe(bodies()[1].send_id);
  });

  it("sends an end and a name only when chosen, and never keeps an older version up to date", async () => {
    const call = vi.fn().mockResolvedValue({ id: "sc1" });
    const { p, bodies } = publisher(call);
    await p.publish("t_1", { ...choices, sync: true }, 1, 2);
    expect(bodies()[0]).toMatchObject({ host_id: "h1", sync: false, version: 1, name: undefined });
    expect(bodies()[0].ends_at ?? bodies()[0].ends_in_days).toBeUndefined();
    const before = Date.now();
    await p.publish("t_1", { hostId: "h1", name: " Customer ", days: 7, sync: true }, 2, 2);
    expect(bodies()[1]).toMatchObject({ sync: true, name: "Customer" });
    expect(bodies()[1].ends_at).toBeGreaterThanOrEqual(endsAfter(7, before));
  });

  it("gives a press the page that is being made, also from a Share opened meanwhile", async () => {
    let answer: (page: object) => void = () => undefined;
    const client = { call: vi.fn(() => new Promise((resolve) => (answer = resolve))) } as unknown as Pick<Client, "call">;
    const first = new Publisher(client).publish("t_1", choices, 2);
    const again = new Publisher(client).publish("t_1", choices, 2);
    expect(client.call).toHaveBeenCalledOnce();
    answer({ id: "sc1" });
    expect(await Promise.all([first, again])).toEqual([{ id: "sc1" }, { id: "sc1" }]);
    void new Publisher(client).publish("t_1", choices, 2);
    expect(client.call).toHaveBeenCalledTimes(2);
  });

  it("sets a Public server itself up as a place first", async () => {
    const call = vi.fn((name: string) => Promise.resolve({ id: name === "share-host-here" ? "h_here" : "sc1" }));
    const { p, bodies } = publisher(call);
    await p.publish("t_1", { ...choices, hostId: "" });
    expect(bodies()[0].host_id).toBe("h_here");
  });
});

describe("the choices of a new page", () => {
  it("says them in a line", () => {
    const place = { hostId: "h1", name: "Acme", address: "acme.test" };
    expect(choicesLine(choices, place)).toEqual({ line: "Never expires", more: "on Acme · Doesn't update" });
    // With one place there is nothing to tell apart.
    expect(choicesLine(choices, undefined).more).toBe("Doesn't update");
    expect(choicesLine({ ...choices, days: 7, name: "Customer", sync: true }, place)).toEqual({
      line: "Expires in 7 days",
      more: "“Customer” · on Acme · Updates with new versions",
    });
  });

  it("offers every place a page can live, and the servers to connect", () => {
    const host = {
      id: "h1",
      name: "Acme",
      url: "https://acme.test",
      agents_may_publish: false,
      publishes: true,
      copies: [],
      created_at: 0,
    };
    const here = { name: "Home", url: "https://home.test", mode: "public" };
    const { places, connect } = publishPlaces(here, [host, { ...host, id: "h2", publishes: false }] satisfies ShareHost[]);
    expect(places).toEqual([
      { hostId: "", name: "Home", address: "home.test", here: true },
      { hostId: "h1", name: "Acme", address: "acme.test", here: false },
    ]);
    expect(connect.map((r) => r.title)).toEqual(["Connect Cadenza Hosted", "Connect another source"]);
    expect(publishPlaces({ ...here, mode: "local" }, []).places).toEqual([]);
  });
});
