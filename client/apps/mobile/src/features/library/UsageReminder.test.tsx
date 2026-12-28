import { expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { AppState } from "react-native";
import { usageAtWarning } from "@cadenza/app-state/test/library";
import { fakeSync } from "../../test/artifact";
import { fakeClient } from "../../test/source";
import { UsageReminder } from "./UsageReminder";

it("says when a server nears its limits, once the app is back in front too, and leads to what it stores", async () => {
  const listen = jest.mocked(AppState.addEventListener).mockClear();
  let usage: object = { artifacts: 1, max_artifacts: 5, bytes: 0, max_bytes: 0 };
  const connection = { client: fakeClient({ usage: () => usage }).client, sync: fakeSync() as never };
  const onSettings = jest.fn();
  await render(<UsageReminder connection={connection} source="Work" refresh={0} onSettings={onSettings} />);
  expect(screen.queryByRole("link")).toBeNull();
  usage = usageAtWarning;
  await act(async () => listen.mock.calls.forEach(([, back]) => back("active")));
  await fireEvent.press(screen.getByRole("link", { name: "Work · Artifacts: 80% used · Settings" }));
  expect(onSettings).toHaveBeenCalledTimes(1);
});
