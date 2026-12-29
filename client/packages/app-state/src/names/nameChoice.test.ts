import { ApiError } from "@cadenza/app-transport";
import { describe, expect, it, vi } from "vitest";
import { NameChoice } from "./nameChoice.ts";
import { NAME_RULE } from "./names.ts";
import { fakeClient, notFree, offline, own, tooSoon } from "../test/nameServer.ts";

const fails = (e: () => Error) =>
  fakeClient({
    "people-set": () => {
      throw e();
    },
  });

describe("choosing a @name after sign-up", () => {
  it("starts with the kept name and saves it", async () => {
    const { client, calls } = fakeClient({ "people-set": () => own({ handle: "mai.tran" }) });
    const choice = new NameChoice(client, own());
    const told = vi.fn();
    choice.subscribe(told);
    expect(choice.getState().typed).toBe("mai.tran");
    expect((await choice.save())?.handle).toBe("mai.tran");
    expect(calls).toEqual([{ name: "people-set", body: { handle: "mai.tran", handle_first: true } }]);
    expect(choice.getState().done).toBe(true);
    expect(told).toHaveBeenCalled();
  });

  it("goes on without asking the server when nothing is typed", async () => {
    const { client, calls } = fakeClient({});
    const choice = new NameChoice(client, own({ suggested: "reader.4821", suggested_from: "nothing", email: "" }));
    await choice.save();
    expect([choice.getState().done, calls]).toEqual([true, []]);
  });

  it("explains wrong letters without asking the server, and a press on the offer fills the field", async () => {
    const { client, calls } = fakeClient({});
    const choice = new NameChoice(client, own());
    choice.type("Mai Trần");
    await choice.save();
    expect(choice.getState()).toMatchObject({ error: NAME_RULE, offer: "Try:", names: ["mai.tran"], done: false });
    expect(calls).toEqual([]);
    choice.pick("mai.tran");
    expect(choice.getState()).toMatchObject({ typed: "mai.tran", error: "", names: [] });
  });

  it("says a name is not free and offers two", async () => {
    const choice = new NameChoice(fails(() => notFree("mai.47", "mai.82")).client, own());
    choice.type("@Mai");
    await choice.save();
    expect(choice.getState()).toMatchObject({ error: "@mai isn't available.", names: ["mai.47", "mai.82"], busy: false, done: false });
  });

  it.each([
    ["no connection", offline],
    ["a server in trouble", () => new ApiError("internal", "oops", 500)],
    ["anything else", () => new Error("what")],
  ])("lets you go on after %s, and says the kept name stays", async (_, e) => {
    const { client } = fakeClient({ people: () => own(), "people-set": () => Promise.reject(e()) });
    const choice = new NameChoice(client, own());
    choice.type("mai.t");
    expect(await choice.save()).toBeUndefined();
    expect(choice.getState()).toMatchObject({
      typed: "mai.t",
      error: "",
      busy: false,
      unsure: false,
      unsaved: "You can continue. @mai.tran stays reserved for you, and you can change it in Settings → People.",
    });
  });

  it.each([
    [400, ["people-set"]],
    [499, ["people-set"]],
    [500, ["people-set", "people"]],
  ])("asks what was saved only when the server didn't say no: %i", async (status, asked) => {
    const { client, calls } = fakeClient({
      people: () => own({ handle: "mai.t" }),
      "people-set": () => Promise.reject(new ApiError("invalid", "no", status)),
    });
    const choice = new NameChoice(client, own());
    choice.type("mai.t");
    await choice.save();
    expect(calls.map((c) => c.name)).toEqual(asked);
  });

  it("goes on when the answer was lost but the name was saved", async () => {
    const { client, calls } = fakeClient({
      people: () => own({ handle: "mai.t" }),
      "people-set": () => Promise.reject(offline()),
    });
    const choice = new NameChoice(client, own());
    choice.type("mai.t");
    expect((await choice.save())?.handle).toBe("mai.t");
    expect(choice.getState()).toMatchObject({ done: true, unsaved: "" });
    expect(calls.map((c) => c.name)).toEqual(["people-set", "people"]);
  });

  it("promises nothing when the answer was lost and the server can't be asked", async () => {
    const choice = new NameChoice(fails(offline).client, own());
    await choice.save();
    expect(choice.getState()).toMatchObject({
      done: false,
      unsure: true,
      unsaved: "The server didn't respond, so your @name may not be saved. You can continue and check it in Settings → People.",
    });
    choice.type("mai");
    expect(choice.getState()).toMatchObject({ unsure: false, unsaved: "" });
  });

  it("has nothing left to ask when another tab chose a name meanwhile", async () => {
    const choice = new NameChoice(fakeClient({ "people-set": () => own({ handle: "mai.vo" }) }).client, own());
    await choice.save();
    expect(choice.getState()).toMatchObject({ done: true, error: "", unsaved: "" });
  });

  it("asks once for two presses", async () => {
    const { client, calls } = fakeClient({ "people-set": () => own({ handle: "mai.tran" }) });
    const choice = new NameChoice(client, own());
    await Promise.all([choice.save(), choice.save()]);
    expect(calls).toHaveLength(1);
  });
});

describe("changing a @name in Settings", () => {
  it("asks a server before v0.3.8 as it always was", async () => {
    const { client, calls } = fakeClient({ "people-set": () => own({ handle: "long", people_field: undefined }) });
    await new NameChoice(client, own({ people_field: undefined, suggested: undefined }), "long").save();
    expect(calls).toEqual([{ name: "people-set", body: { handle: "long" } }]);
  });

  const live = own({ handle: "long.dinh", suggested: undefined });

  it("says who you are when a first choice came too late, and the next press is a change", async () => {
    const { client, calls } = fakeClient({ "people-set": () => live });
    const choice = new NameChoice(client, own(), "long");
    expect(await choice.save()).toBe(live);
    expect(choice.getState()).toMatchObject({
      done: false,
      busy: false,
      error: "You're @long.dinh here now. You chose it in another tab or app.",
    });
    await choice.save();
    expect(calls.map((c) => c.body)).toEqual([{ handle: "long", handle_first: true }, { handle: "long" }]);
  });

  it("asks the server after a lost answer whether the change was saved", async () => {
    let now = live;
    const { client } = fakeClient({ people: () => now, "people-set": () => Promise.reject(offline()) });
    const choice = new NameChoice(client, live, "long");
    await choice.save();
    expect(choice.getState()).toMatchObject({ done: false, unsure: false, unsaved: "The server didn't respond. Try again." });
    now = own({ handle: "long" });
    expect(await choice.save()).toBe(now);
    expect(choice.getState().done).toBe(true);
  });

  it("needs a name, says when it is too soon, and says why it wasn't saved", async () => {
    const empty = new NameChoice(fakeClient({}).client, live, "");
    await empty.save();
    expect(empty.getState()).toMatchObject({ error: NAME_RULE, done: false });
    const soon = new NameChoice(fails(tooSoon).client, live, "long");
    await soon.save();
    expect(soon.getState().error).toBe("You changed your @name less than 30 days ago. You can change it again on 25 January.");
    const away = new NameChoice(fails(offline).client, live, "long");
    await away.save();
    expect(away.getState()).toMatchObject({ unsaved: "No answer.", unsure: true });
  });
});
