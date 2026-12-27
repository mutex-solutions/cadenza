import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import type { DiscoveredServer } from "../../lib/discovery/protocol";
import { FoundOnNetwork } from "./FoundOnNetwork";
import { screenReaderProblems } from "../../test/a11y";

const HOME: DiscoveredServer = {
  serverId: "home",
  name: "Home server",
  mode: "local",
  url: "http://192.168.1.5:7380",
  version: "0.2.4",
};
const WORK: DiscoveredServer = {
  serverId: "work",
  name: "Work",
  mode: "public",
  url: "https://work.local",
  version: "0.2.4",
};

afterEach(() => {
  jest.useRealTimers();
});

describe("FoundOnNetwork", () => {
  it("quietly says it is looking while scanning and nothing is found", async () => {
    await render(<FoundOnNetwork servers={[]} scanning onChoose={() => undefined} />);
    const line = screen.getByText("Looking for servers on your network…");
    expect(line.props.accessibilityLiveRegion).toBe("polite");
    expect(screen.queryByText("Found on this network")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("shows where to find the address from the start, and Search again only once the search is over", async () => {
    jest.useFakeTimers();
    const retry = jest.fn();
    await render(<FoundOnNetwork servers={[]} scanning onChoose={() => undefined} onRetry={retry} />);
    expect(screen.getByText("Looking for servers on your network…")).toBeTruthy();
    expect(screen.getByText(/Use the same Wi-Fi as the server/)).toBeTruthy();
    const button = () => screen.getByTestId("discovery-retry");
    const wait = () => act(async () => void jest.advanceTimersByTime(25_000));
    expect(screen.queryByText("Search again")).toBeNull();
    expect(button()).toHaveTextContent("Searching…");
    expect(button()).toBeDisabled();
    await wait();
    expect(screen.getByText("No server found on this network.")).toBeTruthy();
    expect(button()).toHaveTextContent("Search again");
    await fireEvent.press(button());
    expect(retry).toHaveBeenCalledTimes(1);
    // It looks again, and says so for its whole time.
    expect(screen.getByText("Looking for servers on your network…")).toBeTruthy();
    expect(button()).toBeDisabled();
    await wait();
    expect(button()).toBeEnabled();
  });

  it("stops promising a scan after 25 seconds with nothing found", async () => {
    jest.useFakeTimers();
    await render(<FoundOnNetwork servers={[]} scanning onChoose={() => undefined} />);
    expect(screen.getByText("Looking for servers on your network…")).toBeTruthy();
    await act(async () => {
      jest.advanceTimersByTime(24_999);
    });
    expect(screen.getByText("Looking for servers on your network…")).toBeTruthy();
    await act(async () => {
      jest.advanceTimersByTime(1);
    });
    expect(screen.queryByText("Looking for servers on your network…")).toBeNull();
  });

  it("shows nothing when scanning stopped with no servers", async () => {
    await render(<FoundOnNetwork servers={[]} scanning={false} onChoose={() => undefined} />);
    expect(screen.queryByText("Looking for servers on your network…")).toBeNull();
    expect(screen.queryByText("Found on this network")).toBeNull();
  });

  it("lists servers with a mode badge, url and accessible button, and reports a tap", async () => {
    const onChoose = jest.fn();
    await render(<FoundOnNetwork servers={[HOME, WORK]} scanning onChoose={onChoose} />);
    expect(screen.getByRole("header", { name: "Found on this network" }).props.accessibilityLiveRegion).toBe("polite");

    expect(screen.getByRole("header", { name: "Found on this network" })).toBeTruthy();
    expect(screen.queryByText("Looking for servers on your network…")).toBeNull();
    expect(screen.getByText("Home server").parent).toHaveStyle({ flexWrap: "wrap" });
    expect(screen.getByText("Local")).toBeTruthy();
    expect(screen.getByText(WORK.url)).toBeTruthy();
    expect(screen.getByText("Public")).toBeTruthy();
    expect(screen.getByTestId("discovered-home")).toBeTruthy();
    expect(screen.getByTestId("discovered-work")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Work, Public, https://work.local" })).toBeTruthy();

    await fireEvent.press(screen.getByTestId("discovered-work"));
    expect(onChoose).toHaveBeenCalledWith(WORK);
  });
});
