import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { AppState, type AppStateStatus } from "react-native";
import { DEVICE_POLL_MS, whenHeard } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { SafeArea } from "../../test/safeArea";
import { colorsFor } from "../../lib/palette";
import { fakeClient, InSource } from "../../test/source";
import { tap, withClock } from "../../test/tap";
import { DevicesSection } from "./DevicesSection";
import { screenReaderProblems } from "../../test/a11y";

const NOW = Date.now();
function renderSection(client: ReturnType<typeof fakeClient>["client"], trustedDeviceId?: string) {
  return render(
    <SafeArea>
      <InSource client={client} trustedDeviceId={trustedDeviceId}>
        <DevicesSection />
      </InSource>
    </SafeArea>,
  );
}
const answers = (mode: string) => ({
  version: { mode },
  "trusted-devices": {
    devices: [
      { id: "d1", name: "Galaxy Z Fold 8", kind: "phone", created_at: NOW - 2 * 86_400_000, last_seen_at: 0 },
      { id: "d3", name: "Firefox on laptop", kind: "browser", created_at: NOW - 3 * 86_400_000, last_seen_at: 0 },
    ],
  },
  "trusted-device-requests": {
    requests: [
      {
        id: "r1",
        name: "Pixel 9 (Chrome)",
        code: "482 193",
        kind: "browser",
        where: "192.168.1.9",
        created_at: NOW,
        expires: NOW + 600_000,
      },
    ],
  },
  "trusted-device-approve": (o: { body: { code: string } }) => ({
    id: "d2",
    name: o.body.code === "482 193" ? "Pixel 9 (Chrome)" : "Typed",
  }),
  "trusted-device-deny": undefined,
  "trusted-device-remove": undefined,
});

describe("DevicesSection", () => {
  it("tells the other sections what the server says it can do", async () => {
    const { client } = fakeClient({ version: { mode: "public", features: ["share"] } });
    const heard = jest.fn();
    whenHeard(client, heard);
    await renderSection(client);
    await waitFor(() => expect(heard).toHaveBeenCalledWith(["share"]));
  });

  it("pauses device polls in the background and resumes once on return", async () => {
    const { client, call } = fakeClient(answers("local"));
    const initial = AppState.currentState;
    const listen = jest.mocked(AppState.addEventListener).mockClear();
    const change = (state: AppStateStatus) => {
      AppState.currentState = state;
      for (const [type, f] of listen.mock.calls) if (type === "change") (f as (s: AppStateStatus) => void)(state);
    };
    jest.useFakeTimers();
    try {
      AppState.currentState = "active";
      const view = await renderSection(client);
      expect(call).toHaveBeenCalledWith("trusted-devices");
      call.mockClear();
      await act(async () => {
        change("background");
        jest.advanceTimersByTime(2 * DEVICE_POLL_MS);
      });
      expect(call).not.toHaveBeenCalled();
      await act(async () => change("active"));
      expect(call).toHaveBeenCalledWith("trusted-device-requests");
      call.mockClear();
      await act(async () => void jest.advanceTimersByTime(DEVICE_POLL_MS));
      expect(call).toHaveBeenCalledTimes(2);
      await view.unmount();
      call.mockClear();
      jest.advanceTimersByTime(DEVICE_POLL_MS);
      expect(call).not.toHaveBeenCalled();
    } finally {
      jest.useRealTimers();
      listen.mockClear();
      AppState.currentState = initial;
    }
  });
  it("groups approved clients under Phones and Browsers", async () => {
    const { client } = fakeClient(answers("local"));
    await renderSection(client);
    expect(within(await screen.findByTestId("clients-phones")).getByText("Galaxy Z Fold 8")).toBeTruthy();
    expect(within(screen.getByTestId("clients-browsers")).getByText("Firefox on laptop")).toBeTruthy();
    expect(screen.getByRole("header", { name: "Phones" })).toBeTruthy();
    expect(screen.getByRole("header", { name: "Browsers" })).toBeTruthy();
  });
  it("lists approved devices and the ones waiting, and approves by the shown code", async () => {
    const { client, call } = fakeClient(answers("local"));
    await renderSection(client);
    expect(await screen.findByText("Galaxy Z Fold 8")).toBeTruthy();
    expect(screen.getByText("approved 2 d ago")).toBeTruthy();
    expect(screen.getByText("Pixel 9 (Chrome) wants to connect and shows code 482 193.").props.accessibilityLabel).toMatch(
      /code 4 8 2, 1 9 3\./,
    );
    expect(screen.getByText("Browser · asked just now · from 192.168.1.9")).toHaveStyle({
      color: colorsFor("light", null).colors.mutedOnFill,
    });
    expect(screen.getByText("Only approve a device you have in your hand. It gets the same access you have.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Deny Pixel 9 (Chrome)" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Approve Pixel 9 (Chrome)" }));
    expect((await screen.findByText("Pixel 9 (Chrome) is approved")).props.accessibilityLiveRegion).toBe("polite");
    expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "482 193" } });
    expect(screenReaderProblems()).toEqual([]);
  });
  it("names the code on the buttons when two waiting devices have the same name", async () => {
    const base = answers("local");
    const [first] = base["trusted-device-requests"].requests;
    const { client, call } = fakeClient({
      ...base,
      "trusted-device-requests": {
        requests: [first, { ...first, id: "r2", code: "KQ7-4XM" }, { ...first, id: "r3", name: "Work laptop" }],
      },
    });
    await renderSection(client);
    await fireEvent.press(await screen.findByRole("button", { name: "Approve Pixel 9 (Chrome), code K Q 7, 4 X M" }));
    await waitFor(() => expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "KQ7-4XM" } }));
    await fireEvent.press(await screen.findByRole("button", { name: "Deny Pixel 9 (Chrome), code 4 8 2, 1 9 3" }));
    await waitFor(() => expect(call).toHaveBeenCalledWith("trusted-device-deny", { body: { code: "482 193" } }));
    expect(screen.getByRole("button", { name: "Approve Work laptop" })).toBeTruthy();
  });
  it("a double tap on Approve approves one device, not also the next one, which moves up", async () => {
    const base = answers("local");
    const [first] = base["trusted-device-requests"].requests;
    let requests = [first, { ...first, id: "r2", code: "KQ7-4XM", name: "Work laptop" }];
    const approved: string[] = [];
    const { client } = fakeClient({
      ...base,
      "trusted-device-requests": () => ({ requests }),
      "trusted-device-approve": (o: { body: { code: string } }) => {
        approved.push(o.body.code);
        requests = requests.filter((r) => r?.code !== o.body.code);
        return { id: "d2", name: "Pixel" };
      },
    });
    await withClock(async (later) => {
      await renderSection(client);
      const pixel = await screen.findByRole("button", { name: "Approve Pixel 9 (Chrome)" });
      later(5000);
      await tap(pixel);
      await waitFor(() => expect(screen.queryByRole("button", { name: "Approve Pixel 9 (Chrome)" })).toBeNull());
      later(300);
      await tap(screen.getByRole("button", { name: "Approve Work laptop" }));
      expect(approved).toEqual(["482 193"]);
      later(200);
      await tap(screen.getByRole("button", { name: "Approve Work laptop" }));
      expect(approved).toEqual(["482 193", "KQ7-4XM"]);
    });
  });
  it("approves a typed code, denies and removes", async () => {
    const { client, call } = fakeClient(answers("local"));
    await renderSection(client);
    await screen.findByText("Galaxy Z Fold 8");
    await fireEvent.changeText(screen.getByLabelText("Or type the code"), " KQ7-4XM ");
    await fireEvent.press(screen.getByTestId("device-approve-code"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "KQ7-4XM" } }));
    await fireEvent.press(screen.getByTestId("device-deny-r1"));
    expect(await screen.findByText("Denied. Pixel 9 (Chrome) can't connect")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Remove Galaxy Z Fold 8" }));
    expect(call).not.toHaveBeenCalledWith("trusted-device-remove", { params: { id: "d1" } });
    expect(screen.getByRole("header", { name: "Remove Galaxy Z Fold 8?" })).toBeTruthy();
    expect(screen.getByText("It will be signed out. To use it again, approve it again.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    expect(call).not.toHaveBeenCalledWith("trusted-device-remove", { params: { id: "d1" } });
    await fireEvent.press(screen.getByRole("button", { name: "Remove Galaxy Z Fold 8" }));
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(await screen.findByText("Galaxy Z Fold 8 is signed out")).toBeTruthy();
    expect(call).toHaveBeenCalledWith("trusted-device-remove", { params: { id: "d1" } });
  });
  it("takes a device that is already gone off the list, without an error", async () => {
    let gone = false;
    const { client } = fakeClient({
      ...answers("local"),
      "trusted-devices": () => (gone ? { devices: [] } : answers("local")["trusted-devices"]),
      "trusted-device-remove": () => {
        gone = true;
        throw new ApiError("not_found", "no device d1", 404);
      },
    });
    await renderSection(client);
    await fireEvent.press(await screen.findByRole("button", { name: "Remove Galaxy Z Fold 8" }));
    await fireEvent.press(screen.getByTestId("confirm-action"));
    expect(await screen.findByText("Galaxy Z Fold 8 is signed out")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Remove Galaxy Z Fold 8" })).toBeNull();
    expect(screen.queryByText(/no device/i)).toBeNull();
  });
  it("marks this phone and still confirms before removing it", async () => {
    const { client, call } = fakeClient(answers("local"));
    await renderSection(client, "d1");
    expect(await screen.findByText("Galaxy Z Fold 8")).toBeTruthy();
    expect(screen.getByText(/This phone/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Remove Galaxy Z Fold 8" }));
    expect(screen.getByRole("header", { name: "Remove Galaxy Z Fold 8?" })).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("trusted-device-remove", { params: { id: "d1" } });
    await fireEvent.press(screen.getByTestId("confirm-action"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("trusted-device-remove", { params: { id: "d1" } }));
  });
  it("shows nothing on a server that signs in instead", async () => {
    const { client, call } = fakeClient(answers("public"));
    await renderSection(client);
    await waitFor(() => expect(call).toHaveBeenCalledWith("version"));
    expect(screen.queryByText("Devices")).toBeNull();
    expect(call).not.toHaveBeenCalledWith("trusted-devices");
  });
});
