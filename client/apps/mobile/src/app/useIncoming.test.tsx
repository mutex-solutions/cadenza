import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, cleanup, render, waitFor } from "@testing-library/react-native";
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

const mockShare: { has: boolean; intent: object; reset: jest.Mock } = { has: false, intent: {}, reset: jest.fn() };
jest.mock("expo-share-intent", () => ({
  useShareIntent: () => ({ hasShareIntent: mockShare.has, shareIntent: mockShare.intent, resetShareIntent: mockShare.reset }),
}));

jest.mock("../native/notifications", () => ({
  onRelayPush: () => () => undefined,
  onNotificationTap: () => () => undefined,
}));

function Probe(props: { ready: boolean; sources?: boolean; onLink: (text: string) => void; onFiles?: (f: unknown) => void }) {
  useIncoming(
    { links: props.ready, sources: props.sources ?? props.ready },
    { onLink: props.onLink, onFiles: props.onFiles ?? jest.fn(), onNotification: jest.fn() },
  );
  return <Text>ready</Text>;
}

afterEach(() => {
  cleanup();
  mockShare.has = false;
  mockShare.intent = {};
  mockShare.reset = jest.fn();
});

describe("useIncoming", () => {
  it("handles the same deep link again when it is opened a second time", async () => {
    mockLinking.url = "https://home.example.com/a/t_1";
    mockLinking.listener = undefined;
    const onLink = jest.fn();
    await render(<Probe ready onLink={onLink} />);
    expect(onLink).toHaveBeenCalledTimes(1);
    await act(async () => mockLinking.listener?.({ url: "https://home.example.com/a/t_1" }));
    expect(onLink).toHaveBeenCalledTimes(2);
    await act(async () => mockLinking.listener?.({ url: "https://home.example.com/a/t_2" })); // the hook state change delivers this once
    expect(onLink).toHaveBeenCalledTimes(2);
  });

  it("opens links with no source yet (after Do it later)", async () => {
    mockLinking.url = "https://cadenza.mutex.solutions/p/team-retro";
    mockLinking.listener = undefined;
    const onLink = jest.fn();
    await render(<Probe ready sources={false} onLink={onLink} />);
    await waitFor(() => expect(onLink).toHaveBeenCalledWith("https://cadenza.mutex.solutions/p/team-retro"));
  });

  it("keeps shared files until there is a source to upload them to", async () => {
    mockLinking.url = null;
    mockShare.has = true;
    mockShare.intent = { files: [{ path: "/tmp/a.png", fileName: "a.png", mimeType: "image/png", size: 3 }] };
    const onFiles = jest.fn();
    const ui = await render(<Probe ready sources={false} onLink={jest.fn()} onFiles={onFiles} />);
    expect(onFiles).not.toHaveBeenCalled();
    expect(mockShare.reset).not.toHaveBeenCalled();
    await ui.rerender(<Probe ready sources onLink={jest.fn()} onFiles={onFiles} />);
    await waitFor(() => expect(onFiles).toHaveBeenCalledTimes(1));
    expect(mockShare.reset).toHaveBeenCalled();
  });
});
