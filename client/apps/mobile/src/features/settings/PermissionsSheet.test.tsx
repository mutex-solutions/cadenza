import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { PermissionsSheet } from "./PermissionsSheet";
import { screenReaderProblems } from "../../test/a11y";

describe("PermissionsSheet", () => {
  it("says None only once the server said so, not when it couldn't be read", async () => {
    let down = true;
    const { client } = fakeClient({
      access: () => {
        if (down) throw new ApiError("offline", "Can't reach the server", 0);
        return { level: 2 };
      },
      machines: { machines: [] },
      sessions: { sessions: [] },
      grants: { grants: [] },
      mutes: { mutes: [] },
      "access-requests": { requests: [] },
    });
    const { Wrapper } = shellOf([]);
    const sheet = (visible: boolean) => (
      <Wrapper>
        <InSource client={client}>
          <PermissionsSheet visible={visible} onClose={() => undefined} />
        </InSource>
      </Wrapper>
    );
    const { rerender } = await render(sheet(true));
    expect(await screen.findByText("Can't reach the server.")).toBeTruthy();
    expect(screen.queryByText("None")).toBeNull();
    down = false;
    await rerender(sheet(false));
    await rerender(sheet(true));
    expect(await screen.findByText("None")).toBeTruthy();
    expect(screen.queryByText("Can't reach the server.")).toBeNull();
  });

  it("lists what agents read beyond the level by who, and removes one", async () => {
    const grant = { id: "g1", artifact_id: "t1", scope: "machine", subject_id: "m1", origin: "owner", created_at: 1 };
    const { client, call } = fakeClient({
      access: { level: 2 },
      machines: { machines: [{ id: "m1", name: "vm0", created_at: 0, last_seen_at: 0, sessions: 0 }] },
      sessions: { sessions: [] },
      grants: { grants: [grant] },
      mutes: { mutes: [] },
      "access-requests": { requests: [] },
      library: { items: [{ id: "t1", title: "Plan" }], as_of: 0 },
      "grant-remove": undefined,
      "grant-add": { grant },
    });
    const { Wrapper, shell } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <PermissionsSheet visible onClose={() => undefined} />
        </InSource>
      </Wrapper>,
    );
    const remove = await screen.findByRole("button", { name: /^Remove / });
    await fireEvent.press(remove);
    await waitFor(() => expect(call).toHaveBeenCalledWith("grant-remove", { params: { id: "g1" } }));
    expect(screenReaderProblems()).toEqual([]);
    // Undo is in the sheet, not in a toast hidden behind it.
    const done = await screen.findByText("Removed access to “Plan”");
    expect(done.props.accessibilityLiveRegion).toBe("polite");
    expect(shell.toast).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Undo removing Plan" }));
    await waitFor(() => expect(screen.queryByTestId("permission-removed")).toBeNull());
    expect(call).toHaveBeenCalledWith("grant-add", { body: { artifact_id: "t1", scope: "machine", subject_id: "m1" } });
  });

  it("says after Remove that the session can still edit, by the setting", async () => {
    const grant = { id: "g1", artifact_id: "t1", scope: "session", subject_id: "s_1", origin: "owner", created_at: 1, can_edit: true };
    const session = { id: "s_1", agent: "codex", machine_id: "m1", machine: "vm0", created_at: 0, last_used_at: 0 };
    const { client } = fakeClient({
      access: { level: 2, agents_edit: "each_other" },
      machines: { machines: [{ id: "m1", name: "vm0", created_at: 0, last_seen_at: 0, sessions: 1 }] },
      sessions: { sessions: [session] },
      grants: { grants: [grant] },
      mutes: { mutes: [] },
      "access-requests": { requests: [] },
      library: { items: [{ id: "t1", title: "Plan" }], as_of: 0 },
      "grant-remove": undefined,
      "artifact-access": {
        artifact_id: "t1",
        rule: "follow",
        hidden: false,
        grants: [],
        editors: [{ session_id: "s_1", agent: "codex", machine: "vm0", by: "setting" }],
      },
    });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <PermissionsSheet visible onClose={() => undefined} />
        </InSource>
      </Wrapper>,
    );
    await fireEvent.press(await screen.findByRole("button", { name: /^Remove / }));
    expect(
      await screen.findByText(
        "Removed access to “Plan”. Codex can still edit this: Settings lets your agents edit each other's work. Give it access as Can view to stop that.",
      ),
    ).toBeTruthy();
  });
});
