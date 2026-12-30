import { expect, it, jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { heardFeatures } from "@cadenza/app-state";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { KeysScreen } from "./KeysScreen";

// Counted on the global object: the stand-in may run before anything else in this file does.
const count = globalThis as { keyScreensRun?: number };
jest.mock("./KeySettings", () => {
  const seen = globalThis as { keyScreensRun?: number };
  seen.keyScreensRun = (seen.keyScreensRun ?? 0) + 1;
  return jest.requireActual("./KeySettings");
});

async function open(features: string[]) {
  const { client } = fakeClient({ version: { features } });
  const { Wrapper } = shellOf([]);
  const onBack = jest.fn();
  await render(
    <Wrapper>
      <InSource client={client} serverUrl="https://cadenza.example.com">
        <KeysScreen onBack={onBack} />
      </InSource>
    </Wrapper>,
  );
  await act(async () => undefined);
  return { client, onBack };
}

it("runs the code of the screens about keys only once a source offers them", async () => {
  await open(["share"]);
  expect(count.keyScreensRun ?? 0).toBe(0);
  await open(["agent-keys-v2"]);
  expect(count.keyScreensRun).toBe(1);
});

it("closes an open screen about keys when the source says it has them no more", async () => {
  const { client, onBack } = await open(["agent-keys-v2"]);
  expect(await screen.findByTestId("agent-keys")).toBeTruthy();
  await act(async () => heardFeatures(client, ["share"]));
  expect(screen.queryByTestId("agent-keys")).toBeNull();
  expect(onBack).toHaveBeenCalledTimes(1);
});
