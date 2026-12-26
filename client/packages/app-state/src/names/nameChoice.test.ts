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
    expect(calls).toEqual([{ name: "people-set", body: { handle: "mai.tran" } }]);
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
    expect(choice.getState()).toMatchObject({ error: "@mai is not free here.", names: ["mai.47", "mai.82"], busy: false, done: false });
  });

  it.each([
    ["no connection", offline],
    ["a server in trouble", () => new ApiError("internal", "oops", 500)],
    ["anything else", () => new Error("what")],
  ])("lets you go on after %s, and says the kept name stays", async (_, e) => {
    const choice = new NameChoice(fails(e).client, own());
    choice.type("mai.t");
    expect(await choice.save()).toBeUndefined();
    expect(choice.getState()).toMatchObject({
      typed: "mai.t",
      error: "",
      busy: false,
      unsaved: "You can go on. @mai.tran stays kept for you, and you can change it in Settings → People.",
    });
  });

  it("has nothing left to ask when another tab chose a name meanwhile", async () => {
    const choice = new NameChoice(fails(tooSoon).client, own());
    choice.type("mai.t");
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
  const live = own({ handle: "long.dinh", suggested: undefined });

  it("needs a name, says when it is too soon, and says why it wasn't saved", async () => {
    const empty = new NameChoice(fakeClient({}).client, live, "");
    await empty.save();
    expect(empty.getState()).toMatchObject({ error: NAME_RULE, done: false });
    const soon = new NameChoice(fails(tooSoon).client, live, "long");
    await soon.save();
    expect(soon.getState().error).toBe("You changed your @name less than 30 days ago. You can change it again on 25 January.");
    const away = new NameChoice(fails(offline).client, live, "long");
    await away.save();
    expect(away.getState().unsaved).toBe("No answer.");
  });
});
