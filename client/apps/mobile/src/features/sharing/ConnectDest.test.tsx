import { describe, expect, it, jest } from "@jest/globals";
import { Linking } from "react-native";
import { connectionLine } from "@cadenza/app-state";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, renderInApp } from "../../test/artifact";
import { ConnectDest } from "./ConnectDest";

const PENDING = { id: "cs_1", code: "KQ7-4XM", confirm_url: "https://cz.work.test/connect?code=KQ7-4XM", expires: 0, status: "pending" };
const HOSTED = {
  kind: "connect" as const,
  hosted: true,
  lead: "Publish",
  title: "Connect Cadenza Hosted",
  address: "cadenza.mutex.solutions",
  line: "Home is private. A link anyone can open lives on Cadenza Hosted.",
};
const NAME = `${HOSTED.lead}: ${HOSTED.title}`;
const OTHER = { kind: "connect" as const, hosted: false, title: "Connect another source", address: "", line: "A Public source." };

function setup(row: typeof HOSTED | typeof OTHER, status: string | Error = "pending", start = PENDING) {
  const client = fakeClient({
    "connection-start": () => {
      if (status instanceof Error) throw status;
      return start;
    },
    "connection-status": () => ({ ...start, status }),
  });
  const onConnected = jest.fn();
  return { client, onConnected, ui: <ConnectDest row={row} onConnected={onConnected} pollMs={5} /> };
}

describe("ConnectDest", () => {
  it("connects Cadenza Hosted by a code confirmed there", async () => {
    const s = setup(HOSTED, "connected");
    await renderInApp(s.ui, s);
    expect(screen.getByText("cadenza.mutex.solutions")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: NAME }));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("connection-start", { body: { url: "https://cadenza.mutex.solutions" } }),
    );
    const done = await screen.findByText("Connected. This source can now publish on Cadenza Hosted.");
    expect(done.props.accessibilityLiveRegion).toBe("polite");
    expect(s.onConnected).toHaveBeenCalledTimes(1);
    await fireEvent.press(screen.getByText("Done"));
    expect(screen.getByRole("button", { name: NAME })).toBeTruthy();
  });

  it("opens the source to confirm the code while it waits", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    const s = setup(HOSTED);
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: NAME }));
    const how = await screen.findByText(/confirm code KQ7-4XM/);
    expect(how.props.accessibilityLabel).toMatch(/confirm code K Q 7, 4 X M\. It works/);
    expect(screen.getByText(connectionLine("this source"), { exact: false })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("connect-open"));
    expect(open).toHaveBeenCalledWith(PENDING.confirm_url);
    await fireEvent.press(screen.getByText("Cancel"));
    expect(screen.getByRole("button", { name: NAME })).toBeTruthy();
  });

  it("shows only the code when the address to confirm at is no page for it", async () => {
    const s = setup(HOSTED, "pending", { ...PENDING, confirm_url: "tel:123/connect" });
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: NAME }));
    expect(await screen.findByText(/confirm code KQ7-4XM/)).toBeTruthy();
    expect(screen.queryByTestId("connect-open")).toBeNull();
  });

  it("offers no page to open when the source names one that isn't a web address", async () => {
    const client = fakeClient({
      "connection-start": () => ({ ...PENDING, confirm_url: "cadenza://add-source?url=https://x.test" }),
      "connection-status": () => PENDING,
    });
    await renderInApp(<ConnectDest row={HOSTED} onConnected={jest.fn()} pollMs={60_000} />, { client });
    await fireEvent.press(screen.getByRole("button", { name: NAME }));
    expect(await screen.findByText(/confirm code KQ7-4XM/)).toBeTruthy();
    expect(screen.queryByTestId("connect-open")).toBeNull();
  });

  it("asks for the address of another source, and Cancel puts the row back", async () => {
    const s = setup(OTHER);
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: "Connect another source" }));
    await fireEvent.press(screen.getByText("Cancel"));
    await fireEvent.press(screen.getByRole("button", { name: "Connect another source" }));
    await fireEvent.changeText(screen.getByTestId("host-url"), "https://cz.work.test");
    await fireEvent.press(screen.getByTestId("host-add"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("connection-start", { body: { url: "https://cz.work.test" } }));
    expect(await screen.findByText(/confirm code KQ7-4XM/)).toBeTruthy();
  });

  it("says when the source refused, and lets you try again", async () => {
    const s = setup(HOSTED, "denied");
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: NAME }));
    expect(await screen.findByText("Cadenza Hosted refused the connection.")).toBeTruthy();
    expect(s.onConnected).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByText("Try again"));
    expect(screen.getByRole("button", { name: NAME })).toBeTruthy();
  });

  it("checks again after a failed check, and the code still connects", async () => {
    let calls = 0;
    const client = fakeClient({
      "connection-start": () => PENDING,
      "connection-status": () => {
        calls++;
        if (calls === 1) throw new PlainError("Cadenza is unreachable");
        return { ...PENDING, status: "connected" };
      },
    });
    const onConnected = jest.fn();
    await renderInApp(<ConnectDest row={HOSTED} onConnected={onConnected} pollMs={5} />, { client });
    await fireEvent.press(screen.getByRole("button", { name: NAME }));
    await waitFor(() => expect(onConnected).toHaveBeenCalledTimes(1));
    expect(calls).toBe(2);
  });

  it("offers only to start again when the connection can't finish", async () => {
    const status = jest.fn(() => {
      throw new ApiError("conflict", "connecting to hosted.test did not finish", 409, "start connecting again");
    });
    const client = fakeClient({ "connection-start": () => PENDING, "connection-status": status });
    await renderInApp(<ConnectDest row={HOSTED} onConnected={jest.fn()} pollMs={5} />, { client });
    await fireEvent.press(screen.getByRole("button", { name: NAME }));
    const again = await screen.findByText("Start again");
    expect(screen.getByText(/did not finish/)).toBeTruthy();
    expect(screen.queryByText(/KQ7-4XM/)).toBeNull();
    expect(screen.queryByTestId("connect-check")).toBeNull();
    await fireEvent.press(again);
    expect(screen.getByRole("button", { name: NAME })).toBeTruthy();
    expect(status).toHaveBeenCalledTimes(1);
  });

  it("says why when it can't start", async () => {
    const s = setup(HOSTED, new PlainError("Cadenza Hosted is unreachable"));
    await renderInApp(s.ui, s);
    await fireEvent.press(screen.getByRole("button", { name: NAME }));
    expect(await screen.findByText(/Cadenza Hosted is unreachable/)).toBeTruthy();
  });
});
