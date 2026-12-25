import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { AppState, Text } from "react-native";
import { act, render } from "@testing-library/react-native";
import { screenReaderOn } from "../test/reader";

// Android says when a sheet covers the app's window ("blur") and when it is gone ("focus").
const listeners = new Set<{ type: string; run: () => void }>();
jest.spyOn(AppState, "addEventListener").mockImplementation(((type: string, run: () => void) => {
  const listener = { type, run };
  listeners.add(listener);
  return { remove: () => listeners.delete(listener) };
}) as never);
const { useTitleFocus } = jest.requireActual<typeof import("./useTitleFocus")>("./useTitleFocus");
const say = (type: string) => act(async () => [...listeners].filter((l) => l.type === type).forEach((l) => l.run()));
const later = (ms: number) => act(async () => jest.advanceTimersByTime(ms));

function Screen(props: { title: string }) {
  return <Text ref={useTitleFocus(props.title)}>{props.title}</Text>;
}

describe("useTitleFocus", () => {
  let reader: ReturnType<typeof screenReaderOn>;
  beforeEach(() => {
    jest.useFakeTimers();
    reader = screenReaderOn();
  });
  afterEach(async () => {
    await say("focus");
    reader.off();
    jest.useRealTimers();
  });

  it("goes to the title at once when nothing is in front", async () => {
    await render(<Screen title="Sources" />);
    expect(await reader.focused()).toEqual(["Sources"]);
  });
  it("waits for a sheet to be gone, and for TalkBack's own choice after it", async () => {
    await say("blur");
    await render(<Screen title="Settings" />);
    await later(5000);
    expect(await reader.focused()).toEqual([]);
    await say("focus");
    await later(550);
    expect(await reader.focused()).toEqual([]);
    await later(200);
    expect(await reader.focused()).toEqual(["Settings"]);
    // A sheet opened and closed on the screen later doesn't pull the reader back to the title.
    await say("blur");
    await say("focus");
    await later(5000);
    expect(await reader.focused()).toEqual(["Settings"]);
  });
  it("does nothing when the person has left before", async () => {
    await say("blur");
    const view = await render(<Screen title="Settings" />);
    await say("focus");
    await view.unmount();
    await later(5000);
    expect(await reader.focused()).toEqual([]);
  });
});
