/** Can edit and Can view in the access sheet, and what Remove leaves behind. */
import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { ArtifactAccess } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
import { aSession, fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { AccessSheet } from "./AccessSheet";

const CODEX = aSession({ id: "s_c0de11", agent: "codex", machine: "vm-03", machine_id: "m2" });
const grant = (over: object = {}) => ({
  id: "g1",
  artifact_id: "t1",
  scope: "session",
  subject_id: CODEX.id,
  origin: "request",
  created_at: 1,
  can_edit: true,
  ...over,
});
const maker = { session_id: "s_ma4e", agent: "claude-code", machine: "laptop" };

function setup(
  opts: {
    grants?: object[];
    access?: object;
    afterRemove?: object;
    level?: number;
    wait?: Promise<unknown>;
    copies?: object[];
    failEdit?: boolean;
    afterRule?: object;
    noLevel?: boolean;
  } = {},
) {
  let grants = (opts.grants ?? [grant()]) as unknown as ArtifactAccess["grants"];
  let extra = opts.access;
  const client = fakeClient({
    "artifact-access": () => ({ artifact_id: "t1", rule: "follow", hidden: false, readers: 0, maker, ...extra, grants }),
    "artifact-copies": async () => (await opts.wait, { copies: opts.copies ?? [] }),
    machines: () => ({ machines: [{ id: "m2", name: "vm-03", created_at: 0, last_seen_at: 0, sessions: 1 }] }),
    sessions: () => ({ sessions: [CODEX] }),
    "artifact-access-set": (o) => {
      extra = { ...extra, ...(o as { body: object }).body, ...opts.afterRule };
      return {};
    },
    access: () => {
      if (opts.noLevel) throw new PlainError("Offline");
      return { level: opts.level ?? 1 };
    },
    "grant-edit": (o) => {
      if (opts.failEdit) throw new PlainError("Offline");
      grants = grants.map((g) => ({ ...g, ...(o as { body: object }).body }));
      return {};
    },
    "grant-remove": () => {
      grants = [];
      extra = { ...extra, ...opts.afterRemove };
    },
    "grant-add": () => ({}),
  });
  const s = { client, shell: fakeShell(), sync: fakeSync() };
  /** Another device changed something: the server answers with it, and says so. */
  const elsewhere = async (now: object, kind = "access.changed") => {
    extra = { ...extra, ...now };
    await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear({ seq: 1, at: 1, kind, thread: "t1" })));
  };
  return { ...s, elsewhere, show: (artifact?: object) => renderInApp(<AccessSheet id="t1" artifact={artifact} onClose={jest.fn()} />, s) };
}
const bySetting = (session_id: string, agent: string) => ({ session_id, agent, machine: "vm-03", by: "setting" });
const editing = () => screen.findByRole("switch", { name: "Can edit, Codex · c0de" });

describe("who can edit", () => {
  it("lists the maker, then who can edit and who can view", async () => {
    await setup({ grants: [grant(), grant({ id: "g2", scope: "machine", subject_id: "m2", can_edit: false })] }).show({ kind: "agent" });
    expect(await screen.findByText("Claude Code on laptop")).toBeTruthy();
    expect(screen.getByText("made it · can edit")).toBeTruthy();
    expect(screen.getByText("Can edit · This session")).toBeTruthy();
    expect(screen.getByText("Can view · Any session on that CLI")).toBeTruthy();
    // A whole computer can't be allowed to edit.
    expect(screen.getAllByRole("switch", { name: /^Can edit/ })).toHaveLength(1);
    expect(screenReaderProblems()).toEqual([]);
  });
  it.each([
    [true, false, "Can view · This session", "Codex · c0de can view, not edit, this"],
    [false, true, "Can edit · This session", "Codex · c0de can edit this"],
  ])("switches a session that has can_edit %s", async (from, to, line, toast) => {
    const s = setup({ grants: [grant({ can_edit: from })] });
    await s.show({ kind: "canvas" });
    await editing();
    await waitFor(() => expect(screen.getByRole("switch", { name: "Can edit, Codex · c0de" })).toBeEnabled());
    await fireEvent.press(await editing());
    expect(await screen.findByText(line)).toBeTruthy();
    expect(s.client.call).toHaveBeenCalledWith("grant-edit", { params: { id: "g1" }, body: { can_edit: to } });
    expect(s.shell.toast).toHaveBeenCalledWith(toast);
  });
  it.each([
    [false, false],
    [true, true],
  ])("before the copies are known, a session with can_edit %s can be switched: %s", async (can_edit, enabled) => {
    await setup({ grants: [grant({ can_edit })], wait: new Promise(() => {}) }).show({ kind: "agent" });
    expect((await editing()).props.accessibilityState.disabled ?? false).toBe(!enabled);
  });
  it("keeps what it was when switching fails, and says why", async () => {
    const s = setup({ failEdit: true });
    await s.show({ kind: "agent" });
    await fireEvent.press(await editing());
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(screen.getByText("Can edit · This session")).toBeTruthy();
    expect(s.shell.toast).not.toHaveBeenCalled();
  });
  it("says which copies follow an agent's versions", async () => {
    await setup({ copies: [{ audience: "public", sync: "auto", state: "live" }] }).show({ kind: "agent" });
    expect(await screen.findByText("This has a public page that updates automatically.")).toBeTruthy();
  });
  it.each([
    ["an upload", { kind: "upload" }, grant({ can_edit: false })],
    ["a copy from somebody else", { kind: "agent", origin: { sender: "Mai" } }, grant({ can_edit: false })],
    ["an older server", { kind: "agent" }, grant({ can_edit: undefined })],
  ])("offers no editing on %s", async (_, artifact, g) => {
    await setup({ grants: [g] }).show(artifact);
    expect(await screen.findByRole("button", { name: "Remove Codex · c0de" })).toBeTruthy();
    expect(screen.queryByRole("switch", { name: /^Can edit/ })).toBeNull();
  });
  it("Remove says when that agent can still read it another way", async () => {
    const s = setup({ access: { rule: "machine", machine_id: "m2" } });
    await s.show({ kind: "agent" });
    await fireEvent.press(await screen.findByRole("button", { name: "Remove Codex · c0de" }));
    expect(await screen.findByText("Codex can still read this: agents on vm-03 can.")).toBeTruthy();
    expect(s.shell.toast).toHaveBeenCalledWith("Codex · c0de removed", expect.any(Function));
  });
  it("lists who edits by the setting, and Remove says when that agent still can", async () => {
    const by = (a: { id: string; agent: string }) => ({ session_id: a.id, agent: a.agent, machine: "vm-03", by: "setting" });
    const gemini = by({ id: "s_9e11", agent: "gemini" });
    const s = setup({ access: { editors: [gemini] }, afterRemove: { editors: [gemini, by(CODEX)] } });
    await s.show({ kind: "agent" });
    expect(await screen.findByText("Gemini on vm-03")).toBeTruthy();
    expect(screen.getAllByText("can edit · agents edit each other's work")).toHaveLength(1);
    await fireEvent.press(await screen.findByRole("button", { name: "Remove Codex · c0de" }));
    expect(await screen.findByTestId("still-reads")).toHaveTextContent(
      "Codex can still edit this: Settings lets your agents edit each other's work. Give it access as Can view to stop that.",
    );
    expect(screen.getAllByText("can edit · agents edit each other's work")).toHaveLength(2);
    expect(s.shell.toast).toHaveBeenCalledWith("Codex · c0de removed", expect.any(Function));
  });
  it("stops saying that it can still read once another rule keeps it out", async () => {
    const s = setup({ access: { rule: "agents" } });
    await s.show({ kind: "agent" });
    await fireEvent.press(await screen.findByRole("button", { name: "Remove Codex · c0de" }));
    expect(await screen.findByText("Codex can still read this: all your agents can.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: /^Only you/ }));
    await waitFor(() => expect(screen.queryByTestId("still-reads")).toBeNull());
  });
  it("Remove says nothing more when it can't, and Undo gives editing back", async () => {
    const s = setup();
    await s.show({ kind: "agent" });
    await fireEvent.press(await screen.findByRole("button", { name: "Remove Codex · c0de" }));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Codex · c0de can't read this now", expect.any(Function)));
    expect(screen.queryByTestId("still-reads")).toBeNull();
    await act(async () => s.shell.toast.mock.lastCall?.[1]?.());
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("grant-add", {
        body: { artifact_id: "t1", scope: "session", subject_id: CODEX.id, can_edit: true },
      }),
    );
  });
  it("puts who edits by the setting last, and tells two sessions of one agent apart", async () => {
    await setup({ access: { editors: [bySetting("s_aaaa1", "claude-code"), bySetting("s_bbbb2", "claude-code")] } }).show({
      kind: "agent",
    });
    const rows = await screen.findAllByTestId("access-by-setting");
    expect(rows).toHaveLength(2);
    expect(screen.queryByText("Claude Code on vm-03")).toBeNull();
    // What can be changed comes before them.
    const shown = JSON.stringify(screen.toJSON());
    for (const first of ["Remove Codex · c0de", "Give access"])
      expect(shown.indexOf(first)).toBeLessThan(shown.indexOf("agents edit each other"));
  });
  it("another rule drops the sessions that could edit only by the setting", async () => {
    const s = setup({ access: { rule: "agents", editors: [bySetting("s_9e11", "gemini")] }, afterRule: { editors: [] } });
    await s.show({ kind: "agent" });
    expect(await screen.findByTestId("access-by-setting")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: /^Only you/ }));
    await waitFor(() => expect(screen.queryByTestId("access-by-setting")).toBeNull());
    expect(screen.getByRole("radio", { name: /^Only you/ }).props.accessibilityState.checked).toBe(true);
  });
  it.each(["access.changed", "access.level"])("follows a change on another device while it is open (%s)", async (kind) => {
    const s = setup({ access: { rule: "agents", editors: [bySetting("s_9e11", "gemini")] } });
    await s.show({ kind: "agent" });
    expect(await screen.findByTestId("access-by-setting")).toBeTruthy();
    await s.elsewhere({ rule: "owner", editors: [] }, kind);
    expect(screen.queryByTestId("access-by-setting")).toBeNull();
    expect(screen.getByRole("radio", { name: /^Only you/ }).props.accessibilityState.checked).toBe(true);
  });
  it("shows the latest answer when an earlier one comes in after it", async () => {
    const s = setup({ access: { rule: "agents", editors: [bySetting("s_9e11", "gemini")] } });
    await s.show({ kind: "agent" });
    await screen.findByTestId("access-by-setting");
    const call = s.client.call.getMockImplementation()!;
    let late!: () => void;
    s.client.call.mockImplementationOnce(async (name, o) => {
      const then = await call(name, o);
      await new Promise<void>((r) => (late = r));
      return then;
    });
    await s.elsewhere({});
    await s.elsewhere({ rule: "owner", editors: [] });
    await act(async () => late());
    expect(screen.queryByTestId("access-by-setting")).toBeNull();
  });
  it("without your level, Remove still says what the rule allows", async () => {
    const s = setup({ access: { rule: "agents" }, noLevel: true });
    await s.show({ kind: "agent" });
    await fireEvent.press(await screen.findByRole("button", { name: "Remove Codex · c0de" }));
    expect(await screen.findByText("Codex can still read this: all your agents can.")).toBeTruthy();
    expect(s.shell.toast).toHaveBeenCalledWith("Codex · c0de removed", expect.any(Function));
  });
  it.each([
    ["your level isn't known", { noLevel: true }, "Codex · c0de"],
    ["a whole computer is removed", { grants: [grant({ scope: "machine", subject_id: "m2", can_edit: false })] }, "Agents on vm-03"],
  ])("doesn't say that nothing can read this now when %s", async (_, opts, name) => {
    const s = setup(opts);
    await s.show({ kind: "agent" });
    await fireEvent.press(await screen.findByRole("button", { name: `Remove ${name}` }));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith(`${name} removed`, expect.any(Function)));
  });
  it("offers Undo after Remove in the sheet, where the message can't be seen", async () => {
    const s = setup();
    await s.show({ kind: "agent" });
    await fireEvent.press(await screen.findByRole("button", { name: "Remove Codex · c0de" }));
    await fireEvent.press(await screen.findByRole("button", { name: "Undo, give Codex · c0de access again" }));
    const body = { artifact_id: "t1", scope: "session", subject_id: CODEX.id, can_edit: true };
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("grant-add", { body }));
    await waitFor(() => expect(screen.queryByTestId("removed")).toBeNull());
  });
});
