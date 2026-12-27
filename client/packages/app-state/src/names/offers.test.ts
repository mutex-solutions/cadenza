import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { offerLine, PeopleOffers } from "./offers.ts";
import { fakeClient, offline } from "../test/nameServer.ts";

const thu = { id: "o_1", handle: "thu.le", name: "Thu Lê", known: true };
const rest = () => vi.advanceTimersByTimeAsync(200);

describe("the people a field offers", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("asks once the typing rests, without the @, and shows who the server gives", async () => {
    const { client, calls } = fakeClient({ "people-find": () => ({ people: [thu] }) });
    const offers = new PeopleOffers(client);
    offers.ask("@t");
    await vi.advanceTimersByTimeAsync(150);
    offers.ask("@th");
    await rest();
    expect(calls).toEqual([{ name: "people-find", query: { q: "th" } }]);
    expect(offers.getState().people).toEqual([thu]);
  });

  it("drops an answer that comes after somebody was chosen or something else was typed", async () => {
    const slow: ((r: unknown) => void)[] = [];
    const offers = new PeopleOffers(fakeClient({ "people-find": () => new Promise((r) => slow.push(r)) }).client);
    offers.ask("t");
    await rest();
    offers.ask("th");
    await rest();
    slow[1]?.({ people: [thu] });
    slow[0]?.({ people: [] });
    await rest();
    expect(offers.getState().people).toEqual([thu]);
    offers.ask("thu");
    await rest();
    offers.close();
    slow[2]?.({ people: [thu] });
    await rest();
    expect(offers.getState().people).toEqual([]);
  });

  it("doesn't ask for an email address, but keeps the one name typed whole", async () => {
    const { client, calls } = fakeClient({ "people-find": () => ({ people: [thu] }) });
    const offers = new PeopleOffers(client);
    offers.ask("thu@example.com");
    await rest();
    expect(calls).toEqual([]);
    offers.ask("@Thu.Le");
    await rest();
    expect(offers.getState().people).toEqual([thu]);
  });

  it("stops asking a server without the list, and goes on quietly after another error", async () => {
    const old = fakeClient({});
    const none = new PeopleOffers(old.client);
    none.ask("t");
    await rest();
    none.ask("th");
    await rest();
    expect(old.calls).toHaveLength(1);
    let away = true;
    const offers = new PeopleOffers(
      fakeClient({
        "people-find": () => {
          if (away) throw offline();
          return { people: [thu] };
        },
      }).client,
    );
    offers.ask("t");
    await rest();
    expect(offers.getState().people).toEqual([]);
    away = false;
    offers.ask("th");
    await rest();
    expect(offers.getState().people).toEqual([thu]);
  });

  it("says a former name, and the server when there are several", () => {
    const until = Date.now() + 30 * 24 * 60 * 60 * 1000;
    expect(offerLine(thu)).toBe("@thu.le");
    expect(offerLine({ ...thu, was: "thu", was_until: until }, "a.test")).toMatch(/^@thu\.le on a\.test · was @thu until \d+ \w+$/);
  });
});
