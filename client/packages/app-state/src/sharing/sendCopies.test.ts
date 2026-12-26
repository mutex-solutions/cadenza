import { ApiError } from "@cadenza/app-transport";
import { expect, it, vi } from "vitest";
import { PeopleList } from "../people/peopleList.ts";
import { readRecipient } from "./recipient.ts";
import {
  copiesNotSentLine,
  copiesSentCount,
  copiesSentLine,
  hasEmails,
  latelyGivenTo,
  limitLine,
  sendCopies,
  sendLabel,
  tellPeople,
} from "./sendCopies.ts";

interface Send {
  params: { id: string };
  body: { to: string; host_id?: string; version?: number; send_id: string };
}

function setup(people: string, refuse: (to: string) => unknown = () => undefined) {
  const list = new PeopleList(readRecipient);
  list.type(people);
  const calls: Send[] = [];
  const answer = { refuse };
  const call = vi.fn(async (_: string, opts: Send) => {
    calls.push(opts);
    const e = answer.refuse(opts.body.to);
    if (e) throw e;
    return {};
  });
  const send = (hostId = "") => sendCopies({ call } as never, list, { id: "t_1", hostId, version: 2 });
  const to = () => calls.splice(0).map((c) => c.body.to);
  return { list, calls, send, to, answer };
}

it("sends one call for each, also for what is still typed, each under an id of its own", async () => {
  const s = setup("mai@example.com, @bao, mai@");
  s.list.type("chi");
  const result = await s.send("h1");
  expect(s.calls.map((c) => [c.params.id, c.body.to, c.body.host_id, c.body.version])).toEqual([
    ["t_1", "mai@example.com", "h1", 2],
    ["t_1", "@bao", "h1", 2],
    ["t_1", "@chi", "h1", 2],
  ]);
  const ids = s.calls.map((c) => c.body.send_id);
  expect(new Set(ids).size).toBe(3);
  for (const id of ids) expect(id).toMatch(/^[A-Za-z0-9_-]{8,64}$/);
  expect(result).toEqual({ sent: ["mai@example.com", "@bao", "@chi"], failed: [] });
  // What is no address was never sent and waits to be corrected.
  expect(s.list.getState().boxes.map((b) => b.name)).toEqual(["mai@"]);
});

it("keeps who was refused with the reason, and the next press sends only to them", async () => {
  const s = setup(
    "@mai, @bao, @chi",
    (to) => to === "@bao" && new ApiError("conflict", "@bao already has a copy of this", 409, "remove it first"),
  );
  expect(await s.send()).toEqual({ sent: ["@mai", "@chi"], failed: ["@bao"] });
  expect(s.list.getState()).toMatchObject({
    busy: false,
    boxes: [{ name: "@bao", failed: "@bao already has a copy of this. Remove it first." }],
  });
  s.to();
  s.answer.refuse = () => undefined;
  await s.send();
  expect(s.to()).toEqual(["@bao"]);
  expect(s.list.getState().boxes).toEqual([]);
});

it("asks again under the same id when the answer was lost, and stops there: nobody after it was tried", async () => {
  const s = setup("@mai, @bao, @chi", (to) => to === "@bao" && new ApiError("offline", "The server didn't answer", 0));
  expect(await s.send()).toEqual({ sent: ["@mai"], failed: ["@bao", "@chi"] });
  const first = s.calls.splice(0);
  expect(first.map((c) => c.body.to)).toEqual(["@mai", "@bao"]);
  const [bao, chi] = s.list.getState().boxes;
  expect([bao?.failed, chi?.failed]).toEqual(["The server didn't answer. Press Send again: nobody gets it twice.", undefined]);
  s.answer.refuse = () => undefined;
  await s.send();
  expect(s.calls.map((c) => c.body.to)).toEqual(["@bao", "@chi"]);
  expect(s.calls[0]!.body.send_id).toBe(first[1]!.body.send_id);
});

it.each([
  ["signed out", new ApiError("unauthorized", "sign in", 401)],
  ["asked too often", new ApiError("rate_limited", "too many", 429)],
  ["the other server away", new ApiError("unavailable", "Team did not answer", 503)],
])("stops at the first when nobody would get through: %s", async (_, error) => {
  const s = setup("@mai, @bao", () => error);
  expect((await s.send())?.failed).toEqual(["@mai", "@bao"]);
  expect(s.to()).toEqual(["@mai"]);
});

it("starts a new send for somebody who was not found", async () => {
  const s = setup("@bao", () => new ApiError("not_found", "nobody is @bao", 404));
  await s.send();
  await s.send();
  expect(s.calls[0]!.body.send_id).not.toBe(s.calls[1]!.body.send_id);
});

it("sends nothing twice when pressed twice, and nothing when nobody is ready", async () => {
  const s = setup("@mai, @bao");
  const [first, second] = await Promise.all([s.send(), s.send()]);
  expect([first?.sent, second]).toEqual([["@mai", "@bao"], undefined]);
  expect(s.to()).toEqual(["@mai", "@bao"]);
  s.list.type("mai@");
  expect(await s.send()).toBeUndefined();
  expect(s.list.getState().boxes[0]?.wrong).toMatch(/@handle/);
  expect(s.to()).toEqual([]);
});

it("says how it went", () => {
  expect(["", "@mai"].map((n) => copiesSentLine({ sent: n ? [n] : [], failed: [] }))).toEqual(["", "Sent to @mai"]);
  expect(copiesSentLine({ sent: ["@mai", "@bao"], failed: [] })).toBe("Sent to 2 people");
  expect(copiesNotSentLine({ sent: ["@mai"], failed: [] })).toBe("");
  expect(copiesNotSentLine({ sent: [], failed: ["@bao"] })).toBe("Not sent to @bao: still in the field.");
  expect(copiesNotSentLine({ sent: ["@mai", "@chi"], failed: ["@bao", "@lan"] })).toBe(
    "Sent to 2 people. Not sent to 2 people: still in the field.",
  );
  expect(copiesNotSentLine({ sent: [], failed: ["@bao", "@lan"] }, true)).toBe("Not sent to @bao, @lan. Open Share to try again.");
  expect(copiesNotSentLine({ sent: [], failed: ["@a1", "@b1", "@c1", "@d1"] }, true)).toBe(
    "Not sent to 4 people. Open Share to try again.",
  );
  expect([0, 1, 5].map(sendLabel)).toEqual(["Send", "Send", "Send to 5"]);
});

it("says before sending when the list is over what is left, without saying who has an account", () => {
  const { list } = setup("a@x.com, b@x.com, @bao");
  list.type("c@x.com");
  expect(limitLine(list, "", { copies: 4, invites: 3 })).toBe("");
  expect(limitLine(list, "", { copies: 3, invites: 9 })).toBe("Only 3 of these can go out this hour. The rest stay in the field.");
  expect(limitLine(list, "", { copies: 0, invites: 9 })).toBe("No more copies can go out this hour.");
  expect(limitLine(list, "", { copies: 9, invites: 2 })).toBe(
    "People without an account get an invite, and at most 2 more can go out today.",
  );
  expect(limitLine(list, "", { copies: 9, invites: 0 })).toBe("People without an account get an invite, and no more can go out today.");
  expect(limitLine(new PeopleList(readRecipient), "", { copies: 0, invites: 0 })).toBe("");
});

it("goes by the usual limits for another server, and for one that doesn't say", () => {
  const { list } = setup(Array.from({ length: 21 }, (_, i) => `p${i}@x.com`).join(", "));
  const usual = "People without an account get an invite, and at most 20 more can go out today.";
  expect(limitLine(list, "h1", { copies: 1, invites: 1 })).toBe(usual);
  expect(limitLine(list, "", undefined)).toBe(usual);
});

it("counts the addresses of the next press, also when several are still typed", () => {
  const { list } = setup(Array.from({ length: 62 }, (_, i) => `p${i}@x.com`).join(", "));
  for (const b of list.ready()) list.done(b.id);
  expect(limitLine(list, "", { copies: 5, invites: 1 })).toBe(
    "People without an account get an invite, and at most 1 more can go out today.",
  );
  expect(limitLine(list, "", { copies: 5, invites: 2 })).toBe("");
});

it("tells each person about a page with one call, keeps who failed, and says when no email went out", async () => {
  const list = new PeopleList(readRecipient);
  list.type("mai@example.com, @bao,");
  const call = vi.fn(async (_: string, { body }: { body: { to: string } }) => {
    if (body.to === "@bao") throw new ApiError("not_found", "Nobody has this handle", 404);
    return { to: body.to, state: "told", no_mail: true };
  });
  const done = await tellPeople({ call } as never, list, "sc1");
  expect(call.mock.calls).toEqual([
    ["publish-tell", { params: { id: "sc1" }, body: { to: "mai@example.com" } }],
    ["publish-tell", { params: { id: "sc1" }, body: { to: "@bao" } }],
  ]);
  expect(done).toEqual({ sent: ["mai@example.com"], failed: ["@bao"], noMail: true });
  expect(list.getState().boxes.map((b) => b.name)).toEqual(["@bao"]);
  expect(copiesSentLine({ sent: ["@bao"], failed: [], noMail: true })).toBe("Sent to @bao. No email went out: this server sends none");
});

it("says who has a copy, or how many people", () => {
  expect(copiesSentCount([{ to: "@thu", version: 3 }])).toBe("To @thu · version 3");
  expect(
    copiesSentCount([
      { to: "@thu", version: 3 },
      { to: "@mai", version: 1 },
      { to: "@thu", version: 4 },
    ]),
  ).toBe("To 2 people");
});

it("offers those you gave something to before once each, never somebody blocked or without a handle", () => {
  const p = (handle: string) => ({ id: `o_${handle}`, handle, name: handle, server: "c.test" });
  const all = { sent_to: [p("mai"), p("bao"), { ...p("x"), handle: "" }], contacts: [p("mai"), p("thu")], blocked: [p("bao")] };
  expect(latelyGivenTo(all).map((x) => x.handle)).toEqual(["mai", "thu"]);
  expect(latelyGivenTo({ contacts: [], blocked: [] })).toEqual([]);
});

it("says that no email went out when the server that holds the copies sends none", async () => {
  const { list } = setup("@lan, ");
  const done = await sendCopies({ call: async () => ({ id: "sc_1", no_mail: true }) } as never, list, { id: "t_1", hostId: "" });
  expect(copiesSentLine(done!)).toBe("Sent to @lan. No email went out: this server sends none");
});

it("makes the page only when somebody can be told, and tells those who were in the field at the press", async () => {
  const { list } = setup("mai@, ");
  const told: string[] = [];
  const client = { call: async (_: string, o: Send) => (told.push(`${o.params.id} ${o.body.to}`), {}) } as never;
  let made: (id: string) => void = () => undefined;
  const page = vi.fn(() => new Promise<string>((resolve) => (made = resolve)));
  expect(await tellPeople(client, list, page)).toBeUndefined();
  expect(page).not.toHaveBeenCalled();
  list.put("@mai");
  const done = tellPeople(client, list, page);
  list.type("@bao, ");
  list.remove(list.ready()[0]!.id);
  made("sc9");
  expect((await done)?.sent).toEqual(["@mai"]);
  expect(told).toEqual(["sc9 @mai"]);
});

it("keeps everybody in the field when the page can't be made", async () => {
  const { list } = setup("@mai, ");
  const no = new ApiError("invalid", "no", 400);
  await expect(tellPeople({ call: vi.fn() } as never, list, () => Promise.reject(no))).rejects.toBe(no);
  expect(list.getState()).toMatchObject({ busy: false, boxes: [{ name: "@mai" }] });
});

it("knows whether an email address is among those it goes to, also one still typed", () => {
  const { list } = setup("@mai, lan@, ");
  expect(hasEmails(list)).toBe(false);
  list.type("lan@x.com");
  expect(hasEmails(list)).toBe(true);
});
