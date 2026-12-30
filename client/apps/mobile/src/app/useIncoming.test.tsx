import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, cleanup, render, waitFor } from "@testing-library/react-native";
import { Text } from "../ui/Text";
import { useIncoming } from "./useIncoming";

const mockLinking: { url: string | null; listener?: (event: { url: string }) => void } = { url: null };

const mockClear = jest.fn();
jest.mock("expo-linking", () => ({
  clearInitialURL: () => mockClear(),
  useLinkingURL: () => mockLinking.url,
  addEventListener: (_type: string, listener: (event: { url: string }) => void) => {
    mockLinking.listener = listener;
    return { remove: jest.fn() };
  },
}));

const mockShare: { shared: object | null; failed: boolean; reset: jest.Mock } = { shared: null, failed: false, reset: jest.fn() };
jest.mock("../native/sharedIn", () => ({ useSharedIn: () => ({ ...mockShare }) }));

const mockArrived = jest.fn();
jest.mock("../native/sharedFiles", () => ({ sharedFiles: { arrived: () => mockArrived() } }));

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
      onBadge: jest.fn(),
    },
  );
  return <Text>ready</Text>;
}

afterEach(() => {
  cleanup();
  mockShare.shared = null;
  mockShare.failed = false;
  mockShare.reset = jest.fn();
  mockClear.mockClear();
  mockArrived.mockClear();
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

  it("reads a link to the development app like the official one", async () => {
    mockLinking.url = "cadenza-dev://open?url=https%3A%2F%2Fh.io%2Fa%2Ft_1";
    const onLink = jest.fn();
    await render(<Probe ready onLink={onLink} />);
    expect(onLink).toHaveBeenLastCalledWith("cadenza://open?url=https%3A%2F%2Fh.io%2Fa%2Ft_1");
    await act(async () => mockLinking.listener?.({ url: mockLinking.url ?? "" }));
    expect(onLink).toHaveBeenCalledTimes(2);
    expect(onLink).toHaveBeenLastCalledWith("cadenza://open?url=https%3A%2F%2Fh.io%2Fa%2Ft_1");
  });

  it("makes Expo forget a link once it opened, and not before", async () => {
    mockLinking.url = "cadenza://a/t_1";
    const onLink = jest.fn();
    const ui = await render(<Probe ready={false} onLink={onLink} />);
    expect(mockClear).not.toHaveBeenCalled();
    await ui.rerender(<Probe ready onLink={onLink} />);
    await waitFor(() => expect(onLink).toHaveBeenCalledTimes(1));
    expect(mockClear).toHaveBeenCalledTimes(1);
  });

  it("opens links with no source yet (after Not now)", async () => {
    mockLinking.url = "https://cadenza.mutex.solutions/p/team-retro";
    mockLinking.listener = undefined;
    const onLink = jest.fn();
    await render(<Probe ready sources={false} onLink={onLink} />);
    await waitFor(() => expect(onLink).toHaveBeenCalledWith("https://cadenza.mutex.solutions/p/team-retro"));
  });

  it("keeps shared files until there is a source to upload them to", async () => {
    mockLinking.url = null;
    mockShare.shared = { files: [{ path: "/tmp/a.png", fileName: "a.png", mimeType: "image/png", size: 3 }] };
    const onFiles = jest.fn();
    const ui = await render(<Probe ready sources={false} onLink={jest.fn()} onFiles={onFiles} />);
    expect(onFiles).not.toHaveBeenCalled();
    expect(mockShare.reset).not.toHaveBeenCalled();
    // Its week starts as it comes, not when it can be uploaded.
    expect(mockArrived).toHaveBeenCalledTimes(1);
    await ui.rerender(<Probe ready sources onLink={jest.fn()} onFiles={onFiles} />);
    await waitFor(() => expect(onFiles).toHaveBeenCalledTimes(1));
    expect(mockShare.reset).toHaveBeenCalled();
  });

  it("says so when a share couldn't be read, instead of dropping it", async () => {
    mockLinking.url = null;
    mockShare.failed = true;
    const onShareProblem = jest.fn();
    await render(<Probe ready onLink={jest.fn()} onShareProblem={onShareProblem} />);
    await waitFor(() => expect(onShareProblem).toHaveBeenCalledWith(expect.stringMatching(/^Couldn't read what was shared/)));
    expect(mockShare.reset).toHaveBeenCalled();
  });

  it("says so when what was shared is neither a file nor a link", async () => {
    mockLinking.url = null;
    mockShare.shared = { text: "just some words" };
    const onShareProblem = jest.fn();
    const onFiles = jest.fn();
    await render(<Probe ready onLink={jest.fn()} onFiles={onFiles} onShareProblem={onShareProblem} />);
    await waitFor(() => expect(onShareProblem).toHaveBeenCalledWith("Nothing to add here. Cadenza can add files and links."));
    expect(onFiles).not.toHaveBeenCalled();
  });
});
