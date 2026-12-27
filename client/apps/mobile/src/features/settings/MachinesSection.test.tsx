import { describe, expect, it } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { MachinesSection, machineSub } from "./MachinesSection";

const machine = { id: "m1", name: "Studio", created_at: 1, last_seen_at: 0, sessions: 0 };

describe("machineSub", () => {
  const now = 1_700_000_000_000;
  it("counts a single session and goes offline at five minutes", () => {
    const seen = { ...machine, sessions: 1, last_seen_at: now - 5 * 60_000 };
    expect(machineSub(seen, now - 1)).toBe("1 session · online");
    expect(machineSub(seen, now)).toBe("1 session · seen 5m ago");
  });

  it("shows whole minutes, hours or days offline, or never seen", () => {
    const ago = (minutes: number) => machineSub({ ...machine, sessions: 2, last_seen_at: now - minutes * 60_000 }, now);
    expect(ago(18)).toBe("2 sessions · seen 18m ago");
    expect(ago(125)).toBe("2 sessions · seen 2h ago");
    expect(ago(3 * 1440 + 60)).toBe("2 sessions · seen 3d ago");
    expect(machineSub(machine, now)).toBe("0 sessions · never seen");
  });
});

describe("MachinesSection", () => {
  it("lists machines and approves a pairing only once the code is complete", async () => {
    const { client, call } = fakeClient({
      machines: { machines: [machine, { ...machine, id: "m2", name: "Laptop", sessions: 3, last_seen_at: Date.now() }] },
      "pair-approve": { name: "vm0" },
    });
    const { Wrapper, shell } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <MachinesSection source="Home" />
        </InSource>
      </Wrapper>,
    );
    expect(await screen.findByLabelText("Studio, 0 sessions · never seen")).toBeTruthy();
    expect(screen.getByLabelText("Laptop, 3 sessions · online")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Pair a CLI" }));
    expect(screen.getByRole("header", { name: "Pair a CLI" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Approve" })).toBeDisabled();
    await fireEvent.changeText(screen.getByLabelText("Code"), "kq7 4x");
    expect(screen.getByRole("button", { name: "Approve" })).toBeDisabled();
    await fireEvent.changeText(screen.getByLabelText("Code"), "kq7 4xm");
    await fireEvent.changeText(screen.getByLabelText("Computer name (optional)"), " vm0 ");
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(call).toHaveBeenCalledWith("pair-approve", { body: { code: "KQ7-4XM", name: "vm0" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("vm0 is paired"));
    expect(screen.queryByTestId("pair-sheet")).toBeNull();
  });

  it("lists agent sessions and revokes one", async () => {
    const sess = {
      id: "s1",
      machine_id: "m1",
      machine: "Studio",
      agent: "claude-code",
      repo: "github.com/acme/shop-web",
      created_at: 1,
      last_used_at: 0,
    };
    const { client, call } = fakeClient({ machines: { machines: [machine] }, sessions: { sessions: [sess] }, "session-revoke": undefined });
    const { Wrapper, shell } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <MachinesSection source="Home" />
        </InSource>
      </Wrapper>,
    );
    expect(await screen.findByText("Claude Code · s1")).toBeTruthy();
    expect(screen.getByText(/^Studio · shop-web · started /)).toBeTruthy();
    const revoke = screen.getByRole("button", { name: "Revoke Claude Code · s1" });
    await fireEvent.press(revoke);
    expect(call).toHaveBeenCalledWith("session-revoke", { params: { id: "s1" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Claude Code · s1 can't read anything now"));
  });

  it("says where a session without a repo works, by its folder", async () => {
    const sess = { id: "s2", machine_id: "m1", machine: "Studio", agent: "codex", cwd: "/srv/api", created_at: 1, last_used_at: 0 };
    const { client } = fakeClient({ machines: { machines: [machine] }, sessions: { sessions: [sess] } });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <MachinesSection source="Home" />
        </InSource>
      </Wrapper>,
    );
    expect(await screen.findByText(/^Studio · \/srv\/api · started /)).toBeTruthy();
  });

  it("removes a CLI: tap it, Remove, then confirm", async () => {
    const { client, call } = fakeClient({ machines: { machines: [machine] }, "machine-remove": undefined });
    const { Wrapper, shell } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <MachinesSection source="Home" />
        </InSource>
      </Wrapper>,
    );
    await fireEvent.press(await screen.findByRole("button", { name: "Studio, 0 sessions · never seen" }));
    expect(screen.getByRole("header", { name: "Studio" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("menuitem", { name: "Remove, Its keys stop working right away" }));
    expect(screen.getByRole("header", { name: "Remove Studio?" })).toBeTruthy();
    expect(screen.getByText(/its open requests close/)).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("machine-remove", expect.anything());
    await fireEvent.press(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Removed Studio. Its agents lost all access"));
    expect(call).toHaveBeenCalledWith("machine-remove", { params: { id: "m1" } });
    expect(call.mock.calls.filter((c) => c[0] === "machines")).toHaveLength(2);
    expect(screen.queryByTestId("confirm-sheet")).toBeNull();
  });

  it("keeps the CLI on Keep it, and says why a removal failed", async () => {
    const { client, call } = fakeClient({ machines: { machines: [machine] }, "machine-remove": new PlainError("Offline") });
    const { Wrapper, shell } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <MachinesSection source="Home" />
        </InSource>
      </Wrapper>,
    );
    await fireEvent.press(await screen.findByTestId("machine-m1"));
    await fireEvent.press(screen.getByTestId("machine-remove"));
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    expect(screen.queryByTestId("confirm-sheet")).toBeNull();
    await fireEvent.press(screen.getByTestId("machine-m1"));
    await fireEvent.press(screen.getByTestId("machine-remove"));
    await fireEvent.press(screen.getByRole("button", { name: "Remove" }));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(shell.toast).not.toHaveBeenCalled();
    expect(call).toHaveBeenCalledWith("machine-remove", { params: { id: "m1" } });
  });

  it("says how to pair the first CLI", async () => {
    const { client } = fakeClient({ machines: { machines: [] } });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <MachinesSection source="Home" />
        </InSource>
      </Wrapper>,
    );
    expect(await screen.findByText(/^No CLI is paired with Home\. Run cadenza login/)).toBeTruthy();
    expect(screen.getByRole("header", { name: "CLIs" })).toBeTruthy();
  });
});
