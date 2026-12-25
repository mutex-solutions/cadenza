import { expect, it } from "@jest/globals";
import { screen, waitFor } from "@testing-library/react-native";
import { Text } from "../../ui/Text";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { useArtifactRequests } from "./useArtifactRequests";

it("lists a request an interrupted allow left under way, so it can be tried again", async () => {
  const row = { session_id: "s1", machine_id: "m", agent: "codex", dest: "host", created_at: 0 };
  const client = fakeClient({
    "access-requests": () => ({ requests: [] }),
    sessions: () => ({ sessions: [] }),
    "publish-requests": () => ({
      requests: [
        { ...row, id: "pr1", artifact_id: "t1", status: "publishing" },
        { ...row, id: "pr2", artifact_id: "t1", status: "open" },
        { ...row, id: "pr3", artifact_id: "t2", status: "open" },
      ],
    }),
  });
  function Ids() {
    return (
      <Text testID="ids">
        {useArtifactRequests("t1", null)
          .publishes.map((r) => r.id)
          .join(" ")}
      </Text>
    );
  }
  await renderInApp(<Ids />, { client, shell: fakeShell() });
  await waitFor(() => expect(screen.getByTestId("ids")).toHaveTextContent("pr1 pr2"));
});
