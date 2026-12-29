import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import { offerLine, PeopleOffers } from "./offers.ts";
import { fakeClient, offline } from "../test/nameServer.ts";

const thu = { id: "o_1", handle: "thu.le", name: "Thu Lê", known: true };
const rest = () => vi.advanceTimersByTimeAsync(300);

describe("the people a field offers", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());

  it("asks once the typing rests, without the @, and shows who the server gives", async () => {
    const { client, calls } = fakeClient({ "people-find": () => ({ people: [thu] }) });
    const offers = new PeopleOffers(client);
    offers.ask("@t");
    await vi.advanceTimersByTimeAsync(250);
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

const person = (name: string) => ({ id: name, handle: name.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(" ", "."), name });
const WORLD = [
  "Thu Lê",
  "Thu Phạm",
  "Mai Trần",
  "Minh Hoàng",
  "Alexandra Berg",
  "Bao Nguyen",
  "Charlotte Weiss",
  "Dominik Kowalski",
  "Eleanor Whitfield",
  "Francesca Romano",
  "Gabriel Fontaine",
  "Henrietta Vogel",
  "Isabella Moretti",
  "Jonathan Pierce",
].map(person);

/** A server that answers 60 times a minute, as the real one counts, and finds people by how a word of theirs starts. */
function server(limit = 60) {
  let start = -Infinity;
  let n = 0;
  let refused = 0;
  const { client, calls } = fakeClient({
    "people-find": (o) => {
      if (Date.now() - start >= 60_000) [start, n] = [Date.now(), 0];
      if (++n > limit) {
        refused++;
        const retryAfter = Math.ceil((start + 60_000 - Date.now()) / 1000);
        throw new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter });
      }
      const q = (o.query as { q: string }).q.toLowerCase();
      return {
        people: WORLD.filter((p) => `${p.handle.replace(".", " ")} ${p.name.toLowerCase()}`.split(" ").some((w) => w.startsWith(q))),
      };
    },
  });
  return { offers: new PeopleOffers(client), asked: () => calls.map((c) => (c.query as { q: string }).q), refused: () => refused };
}

describe("a field somebody types in for long", () => {
  beforeEach(() => void vi.useFakeTimers());
  afterEach(() => void vi.useRealTimers());
  const names = (o: PeopleOffers) => o.getState().people.map((p) => p.name);

  it.each([250, 310, 350])("always offers who fits in 60 seconds of typing, a key each %i ms", async (key) => {
    const { offers, refused } = server();
    offers.ask("");
    await rest();
    const end = Date.now() + 60_000;
    for (let i = 0; Date.now() < end; i++) {
      const who = WORLD[i % WORLD.length]!;
      const word = who.handle.split(".")[i % 2]!;
      for (let n = 1; n <= word.length; n++) {
        offers.ask(word.slice(0, n));
        expect(names(offers)).toContain(who.name);
        await vi.advanceTimersByTimeAsync(key);
        expect(names(offers)).toContain(who.name);
      }
      offers.ask("");
      expect(names(offers)).not.toEqual([]);
    }
    // Once told to wait, it does.
    expect(refused()).toBeLessThanOrEqual(1);
  });

  it("asks once for a name of 12 letters typed at 4 keys a second, and at most once for each letter typed slowly", async () => {
    const name = "alexandraber";
    for (const [key, most] of [
      [250, 1],
      [1000, 12],
    ] as const) {
      const { offers, asked } = server();
      const type = async () => {
        for (let n = 1; n <= name.length; n++) {
          offers.ask(name.slice(0, n));
          await vi.advanceTimersByTimeAsync(key);
        }
        await rest();
      };
      await type();
      expect(asked()).toHaveLength(most);
      // Back and forth within the minute, there is nothing new to ask.
      for (let n = name.length; n > 6; n--) {
        offers.ask(name.slice(0, n));
        await vi.advanceTimersByTimeAsync(50);
      }
      await type();
      expect(asked()).toHaveLength(most);
    }
  });

  it("asks again after a minute, and shows who was there meanwhile", async () => {
    const { offers, asked } = server();
    offers.ask("mai");
    await rest();
    offers.close();
    await vi.advanceTimersByTimeAsync(60_000);
    offers.ask("mai");
    expect(names(offers)).toEqual(["Mai Trần"]);
    await rest();
    expect(asked()).toEqual(["mai", "mai"]);
  });

  it("asks by itself once the server's wait is over, and never before", async () => {
    const { offers, asked } = server(1);
    offers.ask("t");
    await rest();
    offers.ask("m");
    await rest();
    // Of the people the first answer had, the one who fits.
    expect(names(offers)).toEqual(["Mai Trần"]);
    offers.ask("mi");
    await vi.advanceTimersByTimeAsync(59_000);
    expect(asked()).toEqual(["t", "m"]);
    await vi.advanceTimersByTimeAsync(1000);
    expect(asked()).toEqual(["t", "m", "mi"]);
    expect(names(offers)).toEqual(["Minh Hoàng"]);
  });

  it("asks when the typing rests, also when an earlier answer comes in between", async () => {
    let answer: (r: unknown) => void = () => undefined;
    const { client, calls } = fakeClient({ "people-find": () => new Promise((r) => (answer = r)) });
    const offers = new PeopleOffers(client);
    offers.ask("t");
    await rest();
    offers.ask("th");
    await vi.advanceTimersByTimeAsync(200);
    answer({ people: [thu, person("Tom Berg")] });
    await vi.advanceTimersByTimeAsync(0);
    expect(names(offers)).toEqual([thu.name]);
    await vi.advanceTimersByTimeAsync(100);
    expect(calls).toHaveLength(2);
  });

  it("asks no more by itself once the field was left", async () => {
    const { offers, asked } = server(1);
    offers.ask("t");
    await rest();
    offers.ask("m");
    await rest();
    offers.close();
    await vi.advanceTimersByTimeAsync(120_000);
    expect(asked()).toEqual(["t", "m"]);
    expect(names(offers)).toEqual([]);
  });

  it("narrows the last list by the start of each word, whatever the accents, until the answer is there", async () => {
    const { offers } = server();
    offers.ask("");
    await rest();
    for (const [typed, who] of [
      ["@th", ["Thu Lê", "Thu Phạm"]],
      ["Phạm th", ["Thu Phạm"]],
      ["tran", ["Mai Trần"]],
      ["THU.LE", ["Thu Lê"]],
      ["ai", []],
      ["!!", []],
      ["thu@example.com", []],
    ] as const) {
      offers.ask(typed);
      expect(names(offers)).toEqual(who);
    }
  });
});
