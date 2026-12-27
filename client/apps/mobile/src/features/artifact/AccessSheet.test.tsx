import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { useState } from "react";
import { Text } from "react-native";
import type { ArtifactAccess } from "@cadenza/app-transport/api";
import { aSession, fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { AccessSheet } from "./AccessSheet";

const MACHINES = [
  { id: "m1", name: "laptop", created_at: 0, last_seen_at: 0, sessions: 1 },
  { id: "m2", name: "desktop", created_at: 0, last_seen_at: 0, sessions: 0 },
];

function setup(access: Partial<ArtifactAccess> = {}, opts: { failSet?: boolean; failLoad?: boolean } = {}) {
  const client = fakeClient({
    "artifact-access": () => {
      if (opts.failLoad) throw new PlainError("Not found");
      return { artifact_id: "t1", rule: "follow", hidden: false, grants: [], readers: 0, ...access };
    },
    machines: () => ({ machines: MACHINES }),
    "artifact-access-set": (o) => {
      if (opts.failSet) throw new PlainError("Forbidden");
      access = { ...access, ...(o as { body: object }).body };
      return {};
    },
  });
  return { client, shell: fakeShell() };
}

const radio = (name: RegExp) => screen.getByRole("radio", { name });

describe("AccessSheet", () => {
  it("shows the signs beside the choices: a person, a person with an agent, and none for the level, which changes", async () => {
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, setup());
    await screen.findByRole("radio", { name: /^Only you/ });
    const drawn = JSON.stringify(screen.toJSON()).match(/M4 21a8|M1\.25 20|Follow my access level"/g);
    // Only you, all agents, and the agents on each of the two CLIs.
    expect(drawn).toEqual(['Follow my access level"', "M4 21a8", "M1.25 20", "M1.25 20", "M1.25 20"]);
  });

  it("clears an earlier failure when a second save of the same rule succeeds", async () => {
    let fail!: () => void;
    let save!: () => void;
    let rule = "follow";
    const first = new Promise((_, reject) => {
      fail = () => reject(new PlainError("Server down"));
    });
    const second = new Promise<void>((resolve) => {
      save = () => {
        rule = "owner";
        resolve();
      };
    });
    const writes = [first, second];
    const client = fakeClient({
      "artifact-access": () => ({ artifact_id: "t1", rule, hidden: false, grants: [], readers: 0 }),
      machines: () => ({ machines: [] }),
      "artifact-access-set": () => writes.shift(),
    });
    const shell = fakeShell();
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, { client, shell });
    const only = await screen.findByRole("radio", { name: /^Only you/ });
    await fireEvent.press(only);
    await fireEvent.press(only);
    expect(writes).toHaveLength(0);
    await act(async () => fail());
    await act(async () => save());
    expect(shell.toast).toHaveBeenCalledWith("Saved");
    expect(radio(/^Only you/).props.accessibilityState.checked).toBe(true);
    expect(screen.queryByText("Server down.")).toBeNull();
  });
  it.each(["saved", "failed"])("a save that %s after another artifact was opened changes nothing there", async (how) => {
    let end!: () => void;
    const rules: Record<string, string> = { t1: "follow", t2: "agents" };
    const client = fakeClient({
      "artifact-access": (o) => {
        const { id } = (o as { params: { id: string } }).params;
        return { artifact_id: id, rule: rules[id], hidden: false, grants: [], readers: 0 };
      },
      machines: () => ({ machines: [] }),
      "artifact-access-set": () =>
        new Promise<void>((resolve, reject) => (end = how === "saved" ? resolve : () => reject(new PlainError("Server down")))),
    });
    function Two() {
      const [id, setId] = useState("t1");
      return (
        <>
          <AccessSheet id={id} onClose={jest.fn()} />
          <Text onPress={() => setId("t2")}>Open the other</Text>
        </>
      );
    }
    await renderInApp(<Two />, { client, shell: fakeShell() });
    await fireEvent.press(await screen.findByRole("radio", { name: /^Only you/ }));
    await fireEvent.press(screen.getByText("Open the other", { includeHiddenElements: true }));
    await waitFor(() => expect(radio(/^All my agents/).props.accessibilityState.checked).toBe(true));
    if (how === "saved") rules.t1 = "owner";
    await act(async () => end());
    expect(screen.queryByText("Server down.")).toBeNull();
    expect(radio(/^All my agents/).props.accessibilityState.checked).toBe(true);
    expect(radio(/^Only you/).props.accessibilityState.checked).toBe(false);
  });
  it("loads the artifact's access and shows the rules and machines with the current one checked", async () => {
    const s = setup({ rule: "machine", machine_id: "m2" });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    expect(await screen.findByRole("radio", { name: /^Follow my access level/ })).toBeTruthy();
    expect(s.client.call).toHaveBeenCalledWith("artifact-access", { params: { id: "t1" } });
    expect(radio(/^Follow my access level/).props.accessibilityState.checked).toBe(false);
    expect(radio(/^Only you/)).toBeTruthy();
    expect(radio(/^All my agents/)).toBeTruthy();
    expect(radio(/^Agents on laptop/).props.accessibilityState.checked).toBe(false);
    expect(radio(/^Agents on desktop/).props.accessibilityState.checked).toBe(true);
    expect(screen.getByRole("switch", { name: "Hide from agents" }).props.accessibilityState.checked).toBe(false);
  });
  it("changing the rule saves it, checks it and confirms", async () => {
    const s = setup();
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    await fireEvent.press(await screen.findByRole("radio", { name: /^Only you/ }));
    expect(s.client.call).toHaveBeenCalledWith("artifact-access-set", {
      params: { id: "t1" },
      body: { rule: "owner", machine_id: undefined, hidden: false },
    });
    expect(radio(/^Only you/).props.accessibilityState.checked).toBe(true);
    expect(radio(/^Follow my access level/).props.accessibilityState.checked).toBe(false);
    expect(s.shell.toast).toHaveBeenCalledWith("Saved");
  });
  it("one machine sends its id", async () => {
    const s = setup();
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    await fireEvent.press(await screen.findByRole("radio", { name: /^Agents on laptop/ }));
    expect(s.client.call).toHaveBeenCalledWith("artifact-access-set", {
      params: { id: "t1" },
      body: { rule: "machine", machine_id: "m1", hidden: false },
    });
    expect(radio(/^Agents on laptop/).props.accessibilityState.checked).toBe(true);
  });
  it("the hide switch keeps the rule and flips hidden", async () => {
    const s = setup({ rule: "owner" });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    await fireEvent.press(await screen.findByRole("switch", { name: "Hide from agents" }));
    expect(s.client.call).toHaveBeenCalledWith("artifact-access-set", {
      params: { id: "t1" },
      body: { rule: "owner", machine_id: undefined, hidden: true },
    });
    expect(screen.getByRole("switch", { name: "Hide from agents" }).props.accessibilityState.checked).toBe(true);
  });
  it("doesn't look hidden while All my agents can read it", async () => {
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, setup({ rule: "agents", hidden: true }));
    const { checked, disabled } = (await screen.findByRole("switch", { name: "Hide from agents" })).props.accessibilityState;
    expect({ checked, disabled }).toEqual({ checked: false, disabled: true });
  });
  it("lists who else is allowed, removes one, and gives access to another", async () => {
    const g = (id: string, scope: string, subject_id: string) => ({
      id,
      artifact_id: "t1",
      scope,
      subject_id,
      origin: "owner",
      created_at: 1,
    });
    const client = fakeClient({
      "artifact-access": () => ({ artifact_id: "t1", rule: "follow", hidden: false, grants: [g("g1", "machine", "m1")] }),
      machines: () => ({ machines: MACHINES }),
      sessions: () => ({ sessions: [] }),
      "grant-remove": () => undefined,
      "grant-add": () => ({}),
    });
    const shell = fakeShell();
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, { client, shell });
    expect(await screen.findByText("Any session on that CLI")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Remove Agents on laptop" }));
    await waitFor(() => expect(client.call).toHaveBeenCalledWith("grant-remove", { params: { id: "g1" } }));
    await fireEvent.press(screen.getByTestId("give-access"));
    await fireEvent.press(screen.getByText("All on desktop"));
    await waitFor(() =>
      expect(client.call).toHaveBeenCalledWith("grant-add", { body: { artifact_id: "t1", scope: "machine", subject_id: "m2" } }),
    );
    expect(shell.toast).toHaveBeenCalledWith("All on desktop can read this");
  });
  it("shows a failed save and keeps the old rule", async () => {
    const s = setup({}, { failSet: true });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    await fireEvent.press(await screen.findByRole("radio", { name: /^Only you/ }));
    expect(await screen.findByText("Forbidden.")).toBeTruthy();
    expect(radio(/^Follow my access level/).props.accessibilityState.checked).toBe(true);
    expect(s.shell.toast).not.toHaveBeenCalled();
  });
  it("shows a failed load", async () => {
    const s = setup({}, { failLoad: true });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    expect(await screen.findByText("Not found.")).toBeTruthy();
    expect(screen.queryByText("Loading…")).toBeNull();
  });
  it("opened again after a failed load, it starts without the old error", async () => {
    const fail = { failLoad: true };
    const s = setup({}, fail);
    const sheet = (id: string | null) => <AccessSheet id={id} onClose={jest.fn()} />;
    let show: (id: string | null) => void = () => undefined;
    function Harness() {
      const [id, setId] = useState<string | null>("t1");
      show = setId;
      return sheet(id);
    }
    await renderInApp(<Harness />, s);
    expect(await screen.findByText("Not found.")).toBeTruthy();
    fail.failLoad = false;
    await act(async () => show(null));
    await act(async () => show("t1"));
    expect(await screen.findByRole("radio", { name: /^Only you/ })).toBeTruthy();
    expect(screen.queryByText("Not found.")).toBeNull();
  });
  it("names sessions as the web does: the agent and the short id", async () => {
    const client = fakeClient({
      "artifact-access": () => ({
        artifact_id: "t1",
        rule: "follow",
        hidden: false,
        grants: [{ id: "g1", artifact_id: "t1", scope: "session", subject_id: "s_3f2abc", origin: "owner", created_at: 1 }],
      }),
      machines: () => ({ machines: [] }),
      sessions: () => ({ sessions: [aSession({ id: "s_3f2abc" }), aSession({ id: "s_9d10ef" })] }),
    });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, { client });
    expect(await screen.findByRole("button", { name: "Remove Claude Code · 3f2a" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("give-access"));
    expect(screen.getByText("Claude Code · 9d10")).toBeTruthy();
  });
  it("loads nothing while closed", async () => {
    const s = setup();
    await renderInApp(<AccessSheet id={null} onClose={jest.fn()} />, s);
    expect(s.client.call).not.toHaveBeenCalled();
    expect(screen.queryByText("Agent access")).toBeNull();
  });
});

it("explains what following the level means on a listed note", async () => {
  await renderInApp(<AccessSheet id="t1" artifact={{ kind: "canvas" }} onClose={jest.fn()} />, setup());
  const follow = await screen.findByRole("radio", { name: /^Follow my access level/ });
  expect(follow).toHaveTextContent(/Agents see the title/);
});

it("says an unpublished note is hidden from agents while it is open, once another device unpublished it", async () => {
  const access: Partial<ArtifactAccess> = {};
  const heard: ((e: object) => void)[] = [];
  const sync = { onChange: (f: (e: object) => void) => (heard.push(f), () => undefined) };
  await renderInApp(<AccessSheet id="t1" artifact={{ kind: "canvas" }} onClose={jest.fn()} />, { ...setup(access), sync: sync as never });
  const follow = await screen.findByRole("radio", { name: /^Follow my access level/ });
  access.unpublished = true;
  await act(async () => heard.forEach((f) => f({ kind: "artifact.unpublished", thread: "t1" })));
  await waitFor(() => expect(follow).toHaveTextContent(/Hidden from agents/));
});
