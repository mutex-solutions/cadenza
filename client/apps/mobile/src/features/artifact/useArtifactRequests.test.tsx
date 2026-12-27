import { expect, it } from "@jest/globals";
import { act, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import { Text } from "../../ui/Text";
import { fakeClient, fakeShell, fakeSync, inApp, renderInApp } from "../../test/artifact";
import { PublishCards } from "./PublishCards";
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

/** The cards of t1: the first load waits for `first`, and the second one, with version 2 and 5 pages, ends before it. */
async function overtaken(first: Promise<{ version: number; pages: number }>) {
  let loads = 0;
  const answer = () => (loads === 1 ? first : Promise.resolve({ version: 2, pages: 5 }));
  const row = {
    id: "pr1",
    artifact_id: "t1",
    status: "open",
    session_id: "s1",
    machine_id: "m",
    agent: "codex",
    dest: "person",
    to: "@bao",
  };
  const client = fakeClient({
    "access-requests": () => {
      loads++;
      return answer().then(() => ({ requests: [] }));
    },
    sessions: () => ({ sessions: [] }),
    "publish-requests": async () => ({ requests: [{ ...row, created_at: 0, ...(await answer()) }] }),
  });
  function Cards({ revision }: { revision: number }) {
    const req = useArtifactRequests("t1", revision);
    return (
      <>
        <PublishCards req={req} above={0} />
        <Text testID="error">{req.error}</Text>
      </>
    );
  }
  const parts = { client, shell: fakeShell() };
  const ui = await renderInApp(<Cards revision={1} />, parts);
  await ui.rerender(inApp(<Cards revision={2} />, parts));
  await waitFor(() => expect(screen.getByText(FIVE)).toBeTruthy());
  expect(loads).toBe(2);
}

const FIVE = "All 5 pages are shared, including collapsed parts.";

it("keeps the newer version and its page count when an earlier load ends last", async () => {
  let release!: (r: { version: number; pages: number }) => void;
  await overtaken(new Promise((resolve) => (release = resolve)));
  await act(async () => release({ version: 1, pages: 2 }));
  expect(screen.getByText(FIVE)).toBeTruthy();
});

it("shows no error of an earlier load once a newer one is in", async () => {
  let fail!: (err: Error) => void;
  await overtaken(new Promise((_, reject) => (fail = reject)));
  await act(async () => fail(new Error("late")));
  expect(screen.getByText(FIVE)).toBeTruthy();
  expect(screen.getByTestId("error")).toHaveTextContent("");
});

it("reads them again once the source is back, and takes its error away", async () => {
  let down = true;
  const client = fakeClient({
    "access-requests": () => (down ? Promise.reject(new ApiError("offline", "Can't reach the server", 0)) : { requests: [] }),
    sessions: () => ({ sessions: [] }),
    "publish-requests": () => ({ requests: [] }),
  });
  const sync = fakeSync();
  function Failure() {
    return <Text testID="failure">{useArtifactRequests("t1", null).error || "none"}</Text>;
  }
  await renderInApp(<Failure />, { client, sync, shell: fakeShell() });
  await waitFor(() => expect(screen.getByTestId("failure")).not.toHaveTextContent("none"));
  down = false;
  await act(async () => sync.onChange.mock.calls.forEach(([hear]) => hear(undefined as never)));
  expect(screen.getByTestId("failure")).toHaveTextContent("none");
});
