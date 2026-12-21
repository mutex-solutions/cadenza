import { describe, expect, it } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { PermissionsSheet } from "./PermissionsSheet";
import { screenReaderProblems } from "../../test/a11y";

describe("PermissionsSheet", () => {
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
    expect(await screen.findByText("Removed. “Plan” follows the level again")).toBeTruthy();
    expect(shell.toast).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("button", { name: "Undo removing Plan" }));
    await waitFor(() => expect(screen.queryByTestId("permission-removed")).toBeNull());
    expect(call).toHaveBeenCalledWith("grant-add", { body: { artifact_id: "t1", scope: "machine", subject_id: "m1" } });
  });
});
