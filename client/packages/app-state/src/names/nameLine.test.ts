import { ApiError } from "@cadenza/app-transport";
import { describe, expect, it, vi } from "vitest";
import { NameLine } from "./nameLine.ts";
import { NAME_RULE } from "./names.ts";
import { changed, fakeClient, notFree, offline, own } from "../test/nameServer.ts";

const liveOwn = own({ handle: "mai.tran", suggested: undefined, people_field: "known" });

describe("the line before a first share", () => {
  it("shows the kept name, sends it, and is gone once it went out", async () => {
    const line = new NameLine(fakeClient({ people: () => own() }).client);
    await line.load();
    expect(line.getState()).toMatchObject({ name: "mai.tran", open: false, field: "everybody" });
    expect(await line.ready()).toEqual({ as: "mai.tran" });
    line.sent("", "mai.tran");
    expect(line.getState()).toMatchObject({ name: "", field: "everybody" });
    expect(await line.ready()).toEqual({ as: "mai.tran" });
  });

  it("isn't there for a live name, which goes along so that a name taken away is noticed", async () => {
    const line = new NameLine(fakeClient({ people: () => liveOwn }).client);
    await line.load();
    expect(line.getState()).toMatchObject({ name: "", field: "known" });
    expect(await line.ready()).toEqual({ as: "mai.tran" });
  });

  it("isn't there on Local or an older server, and the send is as it was", async () => {
    const line = new NameLine(fakeClient({ people: () => own({ people_field: undefined, suggested: undefined }) }).client);
    await line.load();
    expect(line.getState()).toMatchObject({ name: "", field: "" });
    expect(await line.ready()).toEqual({});
  });

  it("sends nothing at a press that came before the line, then goes at the next", async () => {
    let answer: (p: unknown) => void = () => undefined;
    const line = new NameLine(fakeClient({ people: () => new Promise((r) => (answer = r)) }).client);
    void line.load();
    const pressed = line.ready();
    answer(own());
    expect(await pressed).toBeUndefined();
    expect(line.getState()).toMatchObject({ name: "mai.tran", look: "Check the name others will see, then press again." });
    expect(await line.ready()).toEqual({ as: "mai.tran" });
    expect(line.getState().look).toBe("");
  });

  it("reads again at the press when the name couldn't be read, and sends nothing without it", async () => {
    let answer = (): unknown => {
      throw offline();
    };
    const { client, calls } = fakeClient({ people: () => answer() });
    const line = new NameLine(client);
    await line.load();
    const sends: unknown[] = [];
    const send = async (as: object) => void sends.push(as);
    await expect(line.go(send)).rejects.toThrow("no answer");
    expect(calls).toHaveLength(2);
    answer = () => own();
    expect(await line.go(send)).toBeUndefined();
    expect(line.getState()).toMatchObject({ name: "mai.tran", look: "Check the name others will see, then press again." });
    expect(sends).toEqual([]);
  });

  it("sends as before from a Local server that can't ask its source", async () => {
    const line = new NameLine(fakeClient({}).client);
    await line.load("h1");
    expect(await line.ready()).toEqual({});
  });

  it("sends the name typed after Change, and stops at wrong letters", async () => {
    const line = new NameLine(fakeClient({ people: () => own() }).client);
    await line.load();
    line.change();
    expect(line.getState()).toMatchObject({ open: true, typed: "mai.tran" });
    line.type("Mai Trần");
    expect(await line.ready()).toBeUndefined();
    expect(line.getState()).toMatchObject({ error: NAME_RULE, names: ["mai.tran"] });
    line.pick("mai");
    expect(line.getState().error).toBe("");
    expect(await line.ready()).toEqual({ as: "mai" });
  });

  it("opens with free names when the server says it is not free, and leaves other errors to the send", async () => {
    const line = new NameLine(fakeClient({ people: () => own() }).client);
    await line.load();
    line.change();
    line.type("mai");
    await line.ready();
    expect(await line.refused(notFree("mai.47"), "", "mai")).toBe(true);
    expect(line.getState()).toMatchObject({
      open: true,
      typed: "mai",
      error: "@mai isn't available.",
      offer: "Available:",
      names: ["mai.47"],
    });
    expect(await line.refused(new ApiError("not_found", "nobody is @thu", 404), "", "mai")).toBe(false);
  });

  it("shows the next name when an admin took the live one away while the dialog was open", async () => {
    let now = liveOwn;
    const line = new NameLine(fakeClient({ people: () => now }).client);
    await line.load();
    await line.ready();
    now = own({ suggested: "mai.t", handle_taken: "mai.tran" });
    expect(await line.refused(changed("mai.t"), "", "mai.tran")).toBe(true);
    expect(line.getState()).toMatchObject({
      name: "mai.t",
      open: false,
      look: "@mai.tran is not yours any more. Check the name others will see, then press again.",
    });
    expect(await line.ready()).toEqual({ as: "mai.t" });
  });

  it("asks for a name instead of showing one that was made up, and sends nothing without it", async () => {
    const line = new NameLine(fakeClient({ people: () => own({ email: "", suggested: "reader.8339", suggested_from: "nothing" }) }).client);
    await line.load();
    expect(line.getState()).toMatchObject({ asks: true, open: true, typed: "" });
    expect(await line.ready()).toBeUndefined();
    expect(line.getState().look).toBe("Choose your @name, then press again.");
    line.type("mai");
    expect(await line.ready()).toEqual({ as: "mai" });
    line.sent("", "mai");
    expect(line.getState()).toMatchObject({ asks: false, open: false, name: "" });
  });

  it("asks the same for a made-up name on the source it goes through, and keeps what was typed when it is read again", async () => {
    const kept = { suggested: "reader.8339", suggested_from: "nothing", server: "work.test" };
    const line = new NameLine(fakeClient({ "share-host-handle": () => kept }).client);
    await line.load("h1");
    expect(line.getState()).toMatchObject({ asks: true, open: true, typed: "", server: "work.test" });
    line.type("mai");
    await line.load("h1");
    expect(line.getState().typed).toBe("mai");
  });

  it("says who you are when another tab chose meanwhile", async () => {
    let now = own();
    const line = new NameLine(fakeClient({ people: () => now }).client);
    await line.load();
    await line.ready();
    now = liveOwn;
    await line.refused(changed("mai.tran"), "", "mai.tran");
    expect(line.getState()).toMatchObject({ name: "", look: "You're @mai.tran here now. Press again." });
  });

  it("asks the source it goes through, and drops a late answer for the one chosen before", async () => {
    const answers: ((h: unknown) => void)[] = [];
    const { client, calls } = fakeClient({ "share-host-handle": () => new Promise((r) => answers.push(r)) });
    const line = new NameLine(client);
    const first = line.load("h1");
    const second = line.load("h2");
    answers[1]!({ suggested: "mai", server: "two.test" });
    await second;
    answers[0]!({ suggested: "old", server: "one.test" });
    await first;
    expect(line.getState()).toMatchObject({ name: "mai", server: "two.test", field: "" });
    expect(calls.map((c) => c.params)).toEqual([{ id: "h1" }, { id: "h2" }]);
  });

  it("stays for another source: the name went live only on the one that sent", async () => {
    const { client } = fakeClient({ people: () => own(), "share-host-handle": () => ({ suggested: "mai", server: "two.test" }) });
    const [here, there] = [new NameLine(client), new NameLine(client)];
    const stop = [here, there].map((l) => l.subscribe(() => undefined));
    await Promise.all([here.load(), there.load("h2")]);
    await here.go(async () => undefined);
    expect(here.getState().name).toBe("");
    expect(there.getState().name).toBe("mai");
    stop.forEach((f) => f());
  });

  it("puts the name of a send on the source it went through, not on the one chosen meanwhile", async () => {
    const { client } = fakeClient({ people: () => own(), "share-host-handle": () => ({ suggested: "beth", server: "two.test" }) });
    const line = new NameLine(client);
    await line.load();
    let arrive: () => void = () => undefined;
    const send = vi.fn(() => new Promise<void>((r) => (arrive = r)));
    const going = line.go(send);
    await vi.waitFor(() => expect(send).toHaveBeenCalled());
    await line.load("h2");
    arrive();
    expect(await going).toEqual({ out: undefined });
    expect(line.getState()).toMatchObject({ name: "beth" });
    expect(await line.ready()).toEqual({ as: "beth" });
  });

  it("hands on a refusal of a source that is no longer the one shown", async () => {
    const { client } = fakeClient({ people: () => own(), "share-host-handle": () => ({ suggested: "beth", server: "two.test" }) });
    const line = new NameLine(client);
    await line.load();
    const going = line.go(async () => {
      await line.load("h2");
      throw notFree("mai.47");
    });
    await expect(going).rejects.toThrow("not free");
    expect(line.getState()).toMatchObject({ name: "beth", open: false, error: "" });
  });

  it("sends nothing when another source was chosen while the name was read at the press", async () => {
    let answer: (p: unknown) => void = () => undefined;
    const { client } = fakeClient({
      people: () => new Promise((r) => (answer = r)),
      "share-host-handle": () => ({ handle: "beth", server: "two.test" }),
    });
    const line = new NameLine(client);
    void line.load();
    const send = vi.fn();
    const going = line.go(send);
    await line.load("h2");
    answer(own());
    expect(await going).toBeUndefined();
    expect(send).not.toHaveBeenCalled();
  });

  it("forgets what it knew when a refusal can't be followed by a read: the next press reads first", async () => {
    let answer = (): unknown => own();
    const line = new NameLine(fakeClient({ people: () => answer() }).client);
    await line.load();
    await line.ready();
    answer = () => {
      throw offline();
    };
    expect(await line.refused(changed("reader.4821"), "", "mai.tran")).toBe(true);
    expect(line.getState()).toMatchObject({ name: "", look: "Press again." });
    answer = () => own({ suggested: "reader.4821" });
    expect(await line.ready()).toBeUndefined();
    expect(line.getState().name).toBe("reader.4821");
  });

  it("reads once for several lines, and all are gone once one went out", async () => {
    const { client, calls } = fakeClient({ people: () => own() });
    const lines = [new NameLine(client), new NameLine(client)] as const;
    const stop = lines.map((l) => l.subscribe(() => undefined));
    await Promise.all(lines.map((l) => l.load()));
    expect(calls).toHaveLength(1);
    lines[0].change();
    lines[0].type("mai");
    expect(await lines[0].go(async (as) => as)).toEqual({ out: { as: "mai" } });
    expect(lines[1].getState().name).toBe("");
    expect(await lines[1].ready()).toEqual({ as: "mai" });
    stop.forEach((f) => f());
  });

  it("goes under the name shown, keeps a refusal of it, and hands on every other error", async () => {
    const line = new NameLine(fakeClient({ people: () => own() }).client);
    await line.load();
    const refuse = (e: Error) => () => Promise.reject(e);
    expect(await line.go(refuse(notFree("mai.47")))).toBeUndefined();
    expect(line.getState()).toMatchObject({ open: true, error: "@mai.tran isn't available." });
    await expect(line.go(refuse(offline()))).rejects.toThrow("no answer");
    // It didn't go out, so the name is not live and the line stays.
    expect(line.getState().name).toBe("mai.tran");
  });
});
