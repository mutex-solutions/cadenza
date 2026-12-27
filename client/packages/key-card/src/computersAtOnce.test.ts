import { ApiError } from "@cadenza/app-transport";
import type { KeyHelperRow } from "@cadenza/app-transport/keysApi";
import { describe, expect, it } from "vitest";
import { Computers, type ComputerCalls } from "./computers.ts";
import { keyPins } from "./pin.ts";
import { storyValues } from "./test/stories.ts";
import { trustingTools } from "./test/trusting.ts";

const account = storyValues.account ?? "";
const example = JSON.parse(storyValues.pair ?? "") as { public: string; server: string; user: string };

/** Allowed computers whose words were compared here. approve and remove answer for the server. */
async function allowed(machines: string[], approve: ComputerCalls["approve"], remove = async (): Promise<unknown> => undefined) {
  const tools = { ...trustingTools(), pins: keyPins };
  const pub = Uint8Array.from(atob(example.public.replaceAll("-", "+").replaceAll("_", "/")), (c) => c.charCodeAt(0));
  const rows: KeyHelperRow[] = [];
  for (const machine of machines) {
    const { server, user } = example;
    await keyPins.savePin(tools.store, { account, machine }, { pub, server, user, name: machine, warn: "no" }, "compared");
    const statement = JSON.stringify({ ...example, machine });
    rows.push({ machine, name: machine, state: "approved", round: 1, warned: "no", statement, sig: "" });
  }
  const list = new Computers(tools, {
    account: async () => account,
    list: async () => structuredClone(rows),
    approve,
    block: async () => undefined,
    remove,
  });
  await list.load();
  return { list, rows };
}

const settled = async () => {
  for (let i = 0; i < 20; i++) await new Promise((next) => setTimeout(next));
};

/** The call about m_1 runs until it is let go; what is opened meanwhile has to wait. */
async function whileOneRuns(answer: () => void = () => undefined) {
  const sent: string[] = [];
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  const { list, rows } = await allowed(["m_1", "m_2", "m_3"], async (machine) => {
    sent.push(machine);
    await held;
    if (machine === "m_1") answer();
    return { state: "approved", warned: "no" };
  });
  void list.toggle("m_1");
  expect(list.getState().busy).toBe(true);
  return { list, rows, sent, release: () => (release(), settled()) };
}

describe("a computer opened while another call runs", () => {
  it("is allowed once more after it", async () => {
    const { list, sent, release } = await whileOneRuns();
    void list.toggle("m_2");
    expect(sent).toEqual(["m_1"]);
    await release();
    expect(list.getState()).toMatchObject({ open: "m_2", busy: false });
    expect(sent).toEqual(["m_1", "m_2"]);
  });

  it("is not when it was closed again, or another one was opened after it", async () => {
    for (const [opened, want] of [
      [["m_2", "m_2"], ["m_1"]],
      [
        ["m_2", "m_3"],
        ["m_1", "m_3"],
      ],
    ] as const) {
      const { list, sent, release } = await whileOneRuns();
      for (const machine of opened) void list.toggle(machine);
      await release();
      expect(sent).toEqual(want);
    }
  });

  it("is allowed once, however often it was opened meanwhile", async () => {
    const { list, sent, release } = await whileOneRuns();
    for (let i = 0; i < 3; i++) void list.toggle("m_2");
    await release();
    expect(sent).toEqual(["m_1", "m_2"]);
  });

  it("is not once the screen is left", async () => {
    const { list, sent, release } = await whileOneRuns();
    const stop = list.start();
    void list.toggle("m_2");
    stop();
    await release();
    expect(sent).toEqual(["m_1"]);
  });

  it("goes by its row as it is then, and what the first call said stays", async () => {
    const conflict = new ApiError("conflict", "It changed meanwhile.", 409);
    for (const state of ["approved", "blocked"]) {
      const { list, rows, sent, release } = await whileOneRuns(() => {
        throw conflict;
      });
      const [, second] = rows;
      if (second) Object.assign(second, { state, round: 7 });
      void list.toggle("m_2");
      await release();
      expect(sent).toEqual(state === "approved" ? ["m_1", "m_2"] : ["m_1"]);
      expect(list.getState()).toMatchObject({ open: "m_2", busy: false, error: conflict });
    }
  });

  it("stays open when that call removes the other one", async () => {
    let release = () => {};
    const held = new Promise<void>((resolve) => (release = resolve));
    const { list } = await allowed(
      ["m_1", "m_2"],
      async () => ({ state: "approved", warned: "no" }),
      () => held,
    );
    await list.toggle("m_1");
    const [first] = list.getState().computers ?? [];
    if (!first) throw new Error("no computer is listed");
    const removing = list.press("remove", first);
    void list.toggle("m_2");
    release();
    await removing;
    await settled();
    expect(list.getState()).toMatchObject({ open: "m_2", computers: [{ row: { machine: "m_2" } }] });
    const [second] = list.getState().computers ?? [];
    if (second) await list.press("remove", second);
    expect(list.getState()).toMatchObject({ open: undefined, computers: [] });
  });
});

it("shows the stronger warning an approval is answered with", async () => {
  const { list } = await allowed(["m_1"], async () => ({ state: "approved", warned: "yes" }));
  await list.toggle("m_1");
  expect(list.getState().computers?.[0]?.warn).toBe("yes");
});
