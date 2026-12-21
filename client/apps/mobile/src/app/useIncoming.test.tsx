import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, cleanup, render, waitFor } from "@testing-library/react-native";
import { Text } from "../ui/Text";
import { useIncoming } from "./useIncoming";

const mockLinking: { url: string | null; listener?: (event: { url: string }) => void } = { url: null };

jest.mock("expo-linking", () => ({
  useLinkingURL: () => mockLinking.url,
  addEventListener: (_type: string, listener: (event: { url: string }) => void) => {
    mockLinking.listener = listener;
    return { remove: jest.fn() };
  },
}));

const mockShare: { has: boolean; intent: object; reset: jest.Mock; error: string | null } = {
  has: false,
  intent: {},
  reset: jest.fn(),
  error: null,
};
jest.mock("expo-share-intent", () => ({
  useShareIntent: () => ({
    hasShareIntent: mockShare.has,
    shareIntent: mockShare.intent,
    resetShareIntent: mockShare.reset,
    error: mockShare.error,
  }),
}));

jest.mock("../native/notifications", () => ({
  onRelayPush: () => () => undefined,
  onNotificationTap: () => () => undefined,
}));

function Probe(props: {
  ready: boolean;
  sources?: boolean;
  onLink: (text: string) => void;
  onFiles?: (f: unknown) => void;
  onShareProblem?: (message: string) => void;
}) {
  useIncoming(
    { links: props.ready, sources: props.sources ?? props.ready },
    {
      onLink: props.onLink,
      onFiles: props.onFiles ?? jest.fn(),
      onShareProblem: props.onShareProblem ?? jest.fn(),
      onNotification: jest.fn(),
    },
  );
  return <Text>ready</Text>;
}

afterEach(() => {
  cleanup();
  mockShare.has = false;
  mockShare.intent = {};
  mockShare.reset = jest.fn();
  mockShare.error = null;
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

  it("says so when a share couldn't be read, instead of dropping it", async () => {
    mockLinking.url = null;
    mockShare.error = "Cannot parse share intent value !";
    const onShareProblem = jest.fn();
    await render(<Probe ready onLink={jest.fn()} onShareProblem={onShareProblem} />);
    await waitFor(() => expect(onShareProblem).toHaveBeenCalledWith(expect.stringMatching(/^Couldn't read what was shared/)));
    expect(mockShare.reset).toHaveBeenCalled();
  });

  it("takes the files Android hands over along with a problem, rather than dropping them", async () => {
    mockLinking.url = null;
    mockShare.has = true;
    mockShare.error = "cannot retreive absoluteFilePath for content://media/1: No item";
    mockShare.intent = { files: [{ path: "content://media/1", fileName: "a.jpg", mimeType: "image/jpeg", size: 3 }] };
    const onFiles = jest.fn();
    const onShareProblem = jest.fn();
    await render(<Probe ready onLink={jest.fn()} onFiles={onFiles} onShareProblem={onShareProblem} />);
    await waitFor(() => expect(onFiles).toHaveBeenCalledWith([expect.objectContaining({ uri: "content://media/1", name: "a.jpg" })]));
    expect(onShareProblem).not.toHaveBeenCalled();
    expect(mockShare.reset).toHaveBeenCalledTimes(1);
  });

  it("says so when what was shared is neither a file nor a link", async () => {
    mockLinking.url = null;
    mockShare.has = true;
    mockShare.intent = { text: "just some words" };
    const onShareProblem = jest.fn();
    const onFiles = jest.fn();
    await render(<Probe ready onLink={jest.fn()} onFiles={onFiles} onShareProblem={onShareProblem} />);
    await waitFor(() => expect(onShareProblem).toHaveBeenCalledWith("Cadenza takes files and links. Nothing here to add."));
    expect(onFiles).not.toHaveBeenCalled();
  });
});
