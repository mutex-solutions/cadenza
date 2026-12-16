import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, cleanup, render } from "@testing-library/react-native";
import { Text } from "react-native";
import { useIncoming } from "./useIncoming";

const mockLinking: { url: string | null; listener?: (event: { url: string }) => void } = { url: null };

jest.mock("expo-linking", () => ({
  useLinkingURL: () => mockLinking.url,
  addEventListener: (_type: string, listener: (event: { url: string }) => void) => {
    mockLinking.listener = listener;
    return { remove: jest.fn() };
  },
}));

jest.mock("expo-share-intent", () => ({
  useShareIntent: () => ({ hasShareIntent: false, shareIntent: {}, resetShareIntent: jest.fn() }),
}));

jest.mock("../native/notifications", () => ({
  onRelayPush: () => () => undefined,
  onNotificationTap: () => () => undefined,
}));

function Probe(props: { ready: boolean; onLink: (text: string) => void }) {
  useIncoming(props.ready, { onLink: props.onLink, onFiles: jest.fn(), onNotification: jest.fn() });
  return <Text>ready</Text>;
}

afterEach(() => {
  cleanup();
});

describe("useIncoming", () => {
  it("handles the same deep link again when it is opened a second time", async () => {
    mockLinking.url = "https://home.example.com/a/t_1";
    mockLinking.listener = undefined;
    const onLink = jest.fn();
    await render(<Probe ready onLink={onLink} />);
    expect(onLink).toHaveBeenCalledTimes(1);
    act(() => mockLinking.listener?.({ url: "https://home.example.com/a/t_1" }));
    expect(onLink).toHaveBeenCalledTimes(2);
    act(() => mockLinking.listener?.({ url: "https://home.example.com/a/t_2" })); // the hook state change delivers this once
    expect(onLink).toHaveBeenCalledTimes(2);
  });
});
