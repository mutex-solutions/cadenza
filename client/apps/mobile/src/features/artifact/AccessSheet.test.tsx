import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import type { ArtifactAccess } from "@cadenza/app-transport/api";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { AccessSheet } from "./AccessSheet";

const MACHINES = [
  { id: "m1", name: "laptop", created_at: 0, last_seen_at: 0, sessions: 1 },
  { id: "m2", name: "desktop", created_at: 0, last_seen_at: 0, sessions: 0 },
];

function setup(access: Partial<ArtifactAccess> = {}, opts: { failSet?: boolean; failLoad?: boolean } = {}) {
  const client = fakeClient({
    "artifact-access": () => {
      if (opts.failLoad) throw new Error("Not found");
      return { artifact_id: "t1", rule: "follow", hidden: false, grants: [], ...access };
    },
    machines: () => ({ machines: MACHINES }),
    "artifact-access-set": () => {
      if (opts.failSet) throw new Error("Forbidden");
      return {};
    },
  });
  return { client, shell: fakeShell() };
}

const radio = (name: RegExp) => screen.getByRole("radio", { name });

describe("AccessSheet", () => {
  it("loads the artifact's access and shows the rules and machines with the current one checked", async () => {
    const s = setup({ rule: "machine", machine_id: "m2" });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    expect(await screen.findByRole("radio", { name: /^Follow the level/ })).toBeTruthy();
    expect(s.client.call).toHaveBeenCalledWith("artifact-access", { params: { id: "t1" } });
    expect(radio(/^Follow the level/).props.accessibilityState.checked).toBe(false);
    expect(radio(/^Only you/)).toBeTruthy();
    expect(radio(/^All your agents/)).toBeTruthy();
    expect(radio(/^Agents on laptop/).props.accessibilityState.checked).toBe(false);
    expect(radio(/^Agents on desktop/).props.accessibilityState.checked).toBe(true);
    expect(screen.getByRole("switch", { name: "Hide from agents' lists" }).props.accessibilityState.checked).toBe(false);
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
    expect(radio(/^Follow the level/).props.accessibilityState.checked).toBe(false);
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
    const s = setup({ rule: "agents" });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    await fireEvent.press(await screen.findByRole("switch", { name: "Hide from agents' lists" }));
    expect(s.client.call).toHaveBeenCalledWith("artifact-access-set", {
      params: { id: "t1" },
      body: { rule: "agents", machine_id: undefined, hidden: true },
    });
    expect(screen.getByRole("switch", { name: "Hide from agents' lists" }).props.accessibilityState.checked).toBe(true);
  });
  it("counts the permissions given beyond the rule", async () => {
    const s = setup({ grants: [{}, {}] as ArtifactAccess["grants"] });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    expect(await screen.findByText(/Also readable by 2 sessions or machines you allowed/)).toBeTruthy();
  });
  it("shows a failed save and keeps the old rule", async () => {
    const s = setup({}, { failSet: true });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    await fireEvent.press(await screen.findByRole("radio", { name: /^Only you/ }));
    expect(await screen.findByText("Forbidden.")).toBeTruthy();
    expect(radio(/^Follow the level/).props.accessibilityState.checked).toBe(true);
    expect(s.shell.toast).not.toHaveBeenCalled();
  });
  it("shows a failed load", async () => {
    const s = setup({}, { failLoad: true });
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, s);
    expect(await screen.findByText("Not found.")).toBeTruthy();
  });
  it("loads nothing while closed", async () => {
    const s = setup();
    await renderInApp(<AccessSheet id={null} onClose={jest.fn()} />, s);
    expect(s.client.call).not.toHaveBeenCalled();
    expect(screen.queryByText("Who can read this")).toBeNull();
  });
});
