import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react-native";
import { AppState, type AppStateStatus } from "react-native";
import { DEVICE_POLL_MS } from "@cadenza/app-state";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { colorsFor } from "../../lib/palette";
import { screenReaderProblems } from "../../test/a11y";
import { LOCAL, PUBLIC, showPage } from "../../test/settingsPage";
import { memDeviceIds } from "../../test/shellSources";
import { tap, withClock } from "../../test/tap";
import { DevicesPage } from "./DevicesPage";

const NOW = Date.now();
const DAY = 86_400_000;
const pixel = { id: "d1", name: "Pixel 9", kind: "app", current: true, last_used_at: NOW };
const firefox = { id: "d2", name: "Firefox · Linux", kind: "browser", last_used_at: NOW - 21 * DAY };
const studio = { id: "m1", name: "Studio", created_at: 1, last_seen_at: 0, sessions: 0 };
const session = { id: "s1", machine_id: "m1", machine: "Studio", agent: "claude-code", created_at: NOW - 3 * 3_600_000, last_used_at: 0 };
const asks = {
  id: "r1",
  name: "Pixel 9 (Chrome)",
  code: "482 193",
  kind: "browser",
  where: "192.168.1.9",
  created_at: NOW,
  expires: NOW + 600_000,
};

const show = (answers: Record<string, unknown> = {}, trustedDeviceId?: string) =>
  showPage(
    <DevicesPage />,
    {
      version: PUBLIC,
      "signin-devices": { devices: [pixel, firefox] },
      machines: { machines: [studio] },
      sessions: { sessions: [] },
      ...answers,
    },
    { trustedDeviceId },
  );
const local = {
  version: LOCAL,
  "trusted-devices": {
    devices: [
      { id: "d1", name: "Galaxy Z Fold 8", kind: "phone", created_at: NOW - 2 * DAY, last_seen_at: 0 },
      { id: "d3", name: "Firefox on laptop", kind: "browser", created_at: NOW - 3 * DAY, last_seen_at: NOW - 2 * 3_600_000 },
    ],
  },
  "trusted-device-requests": { requests: [asks] },
};
/** Presses the sheet's button twice: it asks first. */
const sure = async () => {
  await fireEvent.press(screen.getByTestId("thing-act"));
  await fireEvent.press(screen.getByTestId("thing-act"));
};

afterEach(() => void jest.restoreAllMocks());

describe("Devices", () => {
  it.each([LOCAL, PUBLIC])("lists a device without offering a refused sign-out in %j", async (version) => {
    const list = { devices: [pixel, { ...firefox, end_refused: true }], end_others_refused: true };
    await show({ version, "signin-devices": list, "trusted-devices": list, "trusted-device-requests": { requests: [] } }, "d1");
    expect(await screen.findByText(firefox.name)).toBeTruthy();
    expect(screen.queryByRole("button", { name: /^Firefox/ })).toBeNull();
    expect(screen.queryByTestId("sign-out-others")).toBeNull();
    expect(screen.getByText(version === LOCAL ? S.settings.removesOnlyOwn : S.settings.signsOutOnlyOwn)).toBeTruthy();
  });

  it.each([LOCAL, PUBLIC])("shows a computer and its session without offering a refused end in %j", async (version) => {
    await show({
      version,
      "trusted-devices": { devices: [] },
      "trusted-device-requests": { requests: [] },
      machines: {
        machines: [
          { ...studio, end_refused: true },
          { ...studio, id: "m2", name: "Laptop" },
        ],
      },
      sessions: { sessions: [{ ...session, end_refused: true }] },
    });
    expect(await screen.findByText("Studio")).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Studio/ })).toBeNull();
    expect(screen.getByRole("button", { name: /^Laptop/ })).toBeTruthy();
    expect(screen.getAllByText(version === LOCAL ? S.settings.removesOnlyOwn : S.settings.signsOutOnlyOwn)).toHaveLength(1);
  });

  it("says nothing of that where every device can be signed out", async () => {
    await show();
    expect(await screen.findByText(firefox.name)).toBeTruthy();
    expect(screen.queryByTestId("only-own")).toBeNull();
  });

  it("lists this phone, the others, the CLIs and the sessions, each with when", async () => {
    await show({
      sessions: { sessions: [session] },
      machines: { machines: [studio, { ...studio, id: "m2", name: "Laptop", last_seen_at: NOW }] },
    });
    expect(await screen.findByLabelText("Pixel 9, This phone")).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Firefox · Linux, \d+ \w+( \d{4})?$/ })).toBeTruthy();
    // Never seen: no time is made up.
    expect(screen.getByRole("button", { name: "Studio" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Laptop, Just now" })).toBeTruthy();
    expect(screen.getByRole("button", { name: /^Claude Code · Studio, 3\sh$/ })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("signs out another device after asking, not this one", async () => {
    let devices = [pixel, firefox];
    const { call, shell } = await show({
      "signin-devices": () => ({ devices }),
      "signin-device-end": () => void (devices = [pixel]),
    });
    await fireEvent.press(await screen.findByTestId("device-d2"));
    await fireEvent.press(screen.getByTestId("thing-act"));
    expect(screen.getByRole("header", { name: "Sign out Firefox · Linux?" })).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("signin-device-end", expect.anything());
    await fireEvent.press(screen.getByRole("button", { name: "Keep it" }));
    await sure();
    expect(call).toHaveBeenCalledWith("signin-device-end", { params: { id: "d2" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Firefox · Linux is signed out"));
    expect(screen.queryByTestId("device-d2")).toBeNull();
    expect(screen.queryByTestId("thing-sheet")).toBeNull();
    expect(screen.queryByTestId("device-d1")).toBeNull();
  });

  it("signs out everywhere else after asking", async () => {
    const { call } = await show({ "signin-devices-end-others": undefined });
    await fireEvent.press(await screen.findByTestId("sign-out-others"));
    expect(screen.getByRole("header", { name: "Sign out everywhere else?" })).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("signin-devices-end-others");
    await fireEvent.press(screen.getByTestId("ask-no"));
    await fireEvent.press(screen.getByTestId("sign-out-others"));
    await fireEvent.press(screen.getByTestId("ask-yes"));
    expect(call).toHaveBeenCalledWith("signin-devices-end-others");
    await waitFor(() => expect(screen.queryByTestId("ask-sheet")).toBeNull());
  });

  it.each([
    ["only this phone is signed in", [pixel]],
    ["this phone was approved by a code, which the server refuses", [{ ...pixel, approved_by: "Firefox" }, firefox]],
  ])("doesn't offer to sign out the others when %s", async (_when, devices) => {
    await show({ "signin-devices": { devices } });
    expect(await screen.findByTestId("this-phone")).toBeTruthy();
    expect(screen.queryByTestId("sign-out-others")).toBeNull();
  });

  it("follows a sign-in and a sign-out made on another device", async () => {
    let devices: object[] = [pixel];
    const { tell } = await show({ "signin-devices": () => ({ devices }) });
    await screen.findByTestId("this-phone");
    devices = [pixel, firefox];
    await act(async () => tell("home", "device.signed_in"));
    expect(screen.getByTestId("device-d2")).toBeTruthy();
    devices = [pixel];
    await act(async () => tell("home", "device.changed"));
    expect(screen.queryByTestId("device-d2")).toBeNull();
  });

  it("removes a CLI after asking, and says why when it can't", async () => {
    let fails = true;
    const { call, shell } = await show({
      "machine-remove": () => {
        if (fails) throw new PlainError("Offline");
      },
    });
    await fireEvent.press(await screen.findByTestId("device-m1"));
    await fireEvent.press(screen.getByTestId("thing-act"));
    expect(screen.getByRole("header", { name: "Remove Studio?" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("thing-act"));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(shell.toast).not.toHaveBeenCalled();
    fails = false;
    await fireEvent.press(screen.getByTestId("thing-act"));
    expect(call).toHaveBeenCalledWith("machine-remove", { params: { id: "m1" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Removed Studio. Its agents lost all access"));
  });

  it("revokes an agent's session after asking", async () => {
    const { call, shell } = await show({ sessions: { sessions: [session] }, "session-revoke": undefined });
    await fireEvent.press(await screen.findByTestId("device-s1"));
    expect(screen.getByTestId("device-when").props.accessibilityLabel).toMatch(/^Started, 3\sh\sago$/);
    expect(screen.getByLabelText("Session, s1")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("thing-act"));
    expect(call).not.toHaveBeenCalledWith("session-revoke", expect.anything());
    await fireEvent.press(screen.getByTestId("thing-act"));
    expect(call).toHaveBeenCalledWith("session-revoke", { params: { id: "s1" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Claude Code · s1 can't read anything now"));
  });

  it("pairs a CLI by its code", async () => {
    const { call, shell } = await show({ "pair-approve": { name: "vm0" } });
    await fireEvent.press(await screen.findByRole("button", { name: "Pair a CLI" }));
    await fireEvent.changeText(screen.getByLabelText("Code"), "kq7 4xm");
    await fireEvent.changeText(screen.getByLabelText("Computer name (optional)"), " vm0 ");
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(call).toHaveBeenCalledWith("pair-approve", { body: { code: "KQ7-4XM", name: "vm0" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("vm0 is paired"));
  });

  it("still lists the devices on a server that lists no sessions", async () => {
    await show({ sessions: new ApiError("not_found", "no such API call", 404) });
    expect(await screen.findByTestId("device-d2")).toBeTruthy();
    expect(screen.queryByText("Sessions")).toBeNull();
  });

  it("approves a new phone by the code it shows, after showing what asked", async () => {
    const asked = { id: "r1", name: "Fold", code: "KQ7-4XM", kind: "phone", where: "203.0.113.7", created_at: NOW, expires: NOW + 600_000 };
    const { call, shell } = await show({ "trusted-device-lookup": asked, "trusted-device-approve": { id: "d3", name: "Fold" } });
    await fireEvent.press(await screen.findByTestId("approve-device"));
    expect(screen.getByText('On the new device, choose "Use a code from a signed-in device".')).toBeTruthy();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy();
    expect(screen.queryByTestId("sheet-close")).toBeNull();
    await fireEvent.changeText(screen.getByTestId("approve-device-code"), " kq7-4xm ");
    await fireEvent.press(screen.getByTestId("approve-device-look"));
    expect(await screen.findByRole("header", { name: "Approve this device?" })).toBeTruthy();
    expect(call).toHaveBeenCalledWith("trusted-device-lookup", { body: { code: "kq7-4xm" } });
    expect(call).not.toHaveBeenCalledWith("trusted-device-approve", expect.anything());
    expect(screen.getByText("This server saw a phone ask just now, from 203.0.113.7.")).toBeTruthy();
    expect(screen.getByText(/It calls itself “Fold”/)).toBeTruthy();
    expect(screen.getByText(/Only approve a device you have in your hand/)).toBeTruthy();
    expect(screen.getByText(/It shows code KQ7-4XM/).props.accessibilityLabel).toMatch(/shows code K Q 7, 4 X M$/);
    await fireEvent.press(screen.getByTestId("approve-device-ok"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Fold is signed in to your account"));
    expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "KQ7-4XM" } });
  });

  it("a double tap on Continue doesn't approve what it finds", async () => {
    const asked = { id: "r1", name: "Fold", code: "KQ7-4XM", kind: "phone", created_at: NOW, expires: NOW + 600_000 };
    await withClock(async (later) => {
      const { call } = await show({ "trusted-device-lookup": asked, "trusted-device-approve": { id: "d3", name: "Fold" } });
      await fireEvent.press(await screen.findByTestId("approve-device"));
      await fireEvent.changeText(screen.getByTestId("approve-device-code"), "kq7-4xm");
      later(5000);
      await tap(screen.getByTestId("approve-device-look"));
      const approve = await screen.findByTestId("approve-device-ok");
      later(300);
      await tap(approve);
      expect(call).not.toHaveBeenCalledWith("trusted-device-approve", expect.anything());
      later(200);
      await tap(approve);
      expect(call).toHaveBeenCalledWith("trusted-device-approve", expect.anything());
    });
  });
});

describe("The devices that get notifications", () => {
  const push = (id: string, name: string, last_ok_at: number) => ({ id, name, provider: "relay", created_at: 1, last_ok_at });
  const failure = { id: "n2", device: "p2", provider: "relay", title: "", body: "", status: "failed", created_at: NOW - 60_000 };
  const answers = {
    devices: { devices: [push("p1", "Pixel 9", NOW), push("p2", "iPad", NOW - DAY), push("p3", "Tablet", NOW - 2 * 3_600_000)] },
    notifications: { items: [failure] },
  };
  const page = (more: object = {}) =>
    showPage(
      <DevicesPage />,
      {
        version: PUBLIC,
        "signin-devices": { devices: [pixel] },
        machines: { machines: [] },
        sessions: { sessions: [] },
        ...answers,
        ...more,
      },
      { devices: memDeviceIds("p1") },
    );

  it("lists them with when the last one arrived, and which gets none any more", async () => {
    await page();
    const list = within(await screen.findByTestId("notified"));
    expect(list.getByLabelText("Pixel 9, This phone")).toBeTruthy();
    expect(list.getByRole("button", { name: "iPad, Send failed" })).toBeTruthy();
    expect(list.getByRole("button", { name: /^Tablet, 2\sh$/ })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("stops them on one after asking, and it leaves the list", async () => {
    let { devices } = answers.devices;
    const { call, shell } = await page({
      devices: () => ({ devices }),
      "device-remove": () => void (devices = devices.filter((d) => d.id !== "p2")),
    });
    await fireEvent.press(await screen.findByTestId("device-push-p2"));
    expect(screen.getByLabelText("Last delivered, Yesterday")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Turn off" }));
    expect(screen.getByRole("header", { name: "Turn off notifications on iPad?" })).toBeTruthy();
    expect(call).not.toHaveBeenCalledWith("device-remove", expect.anything());
    await fireEvent.press(screen.getByTestId("thing-act"));
    expect(call).toHaveBeenCalledWith("device-remove", { params: { id: "p2" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("iPad no longer gets notifications"));
    expect(screen.queryByTestId("device-push-p2")).toBeNull();
  });

  it("shows nothing of them where nobody gets any, or the server can't say", async () => {
    await page({ devices: { devices: [] } });
    await screen.findByTestId("this-phone");
    expect(screen.queryByText("Notifications")).toBeNull();
    await screen.unmount();
    await page({ devices: new ApiError("internal", "no", 500) });
    expect(await screen.findByTestId("this-phone")).toBeTruthy();
    expect(screen.queryByText("Notifications")).toBeNull();
  });
});

describe("Devices of a Local server", () => {
  const openApprove = async () => fireEvent.press(await screen.findByTestId("approve-device"));

  it("marks this phone, which nothing removes, and takes another off after asking", async () => {
    const { call, shell } = await show({ ...local, "trusted-device-remove": undefined }, "d1");
    expect(await screen.findByLabelText("Galaxy Z Fold 8, This phone")).toBeTruthy();
    expect(screen.queryByTestId("sign-out-others")).toBeNull();
    await fireEvent.press(screen.getByTestId("device-d3"));
    await sure();
    expect(call).toHaveBeenCalledWith("trusted-device-remove", { params: { id: "d3" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Firefox on laptop is signed out"));
  });

  it("takes a device that is already gone off the list, without an error", async () => {
    let gone = false;
    const { shell } = await show({
      ...local,
      "trusted-devices": () => (gone ? { devices: [] } : local["trusted-devices"]),
      "trusted-device-remove": () => {
        gone = true;
        throw new ApiError("not_found", "no device d1", 404);
      },
    });
    await fireEvent.press(await screen.findByTestId("device-d1"));
    await sure();
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Galaxy Z Fold 8 is signed out"));
    expect(screen.queryByTestId("device-d1")).toBeNull();
    expect(screen.queryByText(/no device/i)).toBeNull();
  });

  it("shows what asks to connect, and approves it by the shown code", async () => {
    const { call, shell } = await show({ ...local, "trusted-device-approve": { id: "d2", name: "Pixel 9 (Chrome)" } });
    await screen.findByTestId("device-d1");
    await openApprove();
    expect((await screen.findByText("Pixel 9 (Chrome) wants to connect and shows code 482 193.")).props.accessibilityLabel).toMatch(
      /code 4 8 2, 1 9 3\./,
    );
    expect(screen.getByText("Browser · asked just now · from 192.168.1.9")).toHaveStyle({
      color: colorsFor("light", null).colors.mutedOnFill,
    });
    expect(screen.getByText("Only approve a device you have in your hand. It gets the same access you have.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Approve Pixel 9 (Chrome)" }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Pixel 9 (Chrome) is approved"));
    expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "482 193" } });
  });

  it("approves a typed code and denies", async () => {
    const { call, shell } = await show({
      ...local,
      "trusted-device-approve": { id: "d2", name: "Typed" },
      "trusted-device-deny": undefined,
    });
    await openApprove();
    await fireEvent.changeText(await screen.findByLabelText("Or type the code"), " KQ7-4XM ");
    await fireEvent.press(screen.getByTestId("device-approve-code"));
    await waitFor(() => expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "KQ7-4XM" } }));
    await fireEvent.press(screen.getByTestId("device-deny-r1"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Denied. Pixel 9 (Chrome) can't connect"));
    expect(call).toHaveBeenCalledWith("trusted-device-deny", { body: { code: "482 193" } });
  });

  it("names the code on the buttons when two waiting devices have the same name", async () => {
    const requests = [asks, { ...asks, id: "r2", code: "KQ7-4XM" }, { ...asks, id: "r3", name: "Work laptop" }];
    await show({ ...local, "trusted-device-requests": { requests } });
    await openApprove();
    expect(await screen.findByRole("button", { name: "Approve Pixel 9 (Chrome), code K Q 7, 4 X M" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Deny Pixel 9 (Chrome), code 4 8 2, 1 9 3" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Approve Work laptop" })).toBeTruthy();
  });

  it("a double tap on Approve approves one device, not also the next one, which moves up", async () => {
    let requests = [asks, { ...asks, id: "r2", code: "KQ7-4XM", name: "Work laptop" }];
    const approved: string[] = [];
    await withClock(async (later) => {
      await show({
        ...local,
        "trusted-device-requests": () => ({ requests }),
        "trusted-device-approve": (o: { body: { code: string } }) => {
          approved.push(o.body.code);
          requests = requests.filter((r) => r.code !== o.body.code);
          return { id: "d2", name: "Pixel" };
        },
      });
      await openApprove();
      const first = await screen.findByTestId("device-approve-r1");
      later(5000);
      await tap(first);
      await waitFor(() => expect(screen.queryByTestId("device-approve-r1")).toBeNull());
      later(300);
      await tap(screen.getByTestId("device-approve-r2"));
      expect(approved).toEqual(["482 193"]);
      later(200);
      await tap(screen.getByTestId("device-approve-r2"));
      expect(approved).toEqual(["482 193", "KQ7-4XM"]);
    });
  });

  it("says that a device waits before anybody opens Approve device, and leads there", async () => {
    let requests = [asks];
    const { call } = await show({
      ...local,
      "trusted-device-requests": () => ({ requests }),
      "trusted-device-approve": { name: asks.name },
    });
    const check = await screen.findByRole("button", { name: "Check, Pixel 9 (Chrome), Waiting for approval" });
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(check);
    expect(screen.getByTestId("pending-devices")).toBeTruthy();
    requests = [];
    await fireEvent.press(screen.getByTestId("device-approve-r1"));
    expect(call).toHaveBeenCalledWith("trusted-device-approve", { body: { code: "482 193" } });
    await waitFor(() => expect(screen.queryByTestId("waits-r1")).toBeNull());
  });

  it("looks for requests while the page is open, and not in the background", async () => {
    const listen = jest.mocked(AppState.addEventListener).mockClear();
    const initial = AppState.currentState;
    const change = (state: AppStateStatus) => {
      AppState.currentState = state;
      for (const [type, f] of listen.mock.calls) if (type === "change") (f as (s: AppStateStatus) => void)(state);
    };
    jest.useFakeTimers();
    try {
      AppState.currentState = "active";
      const { call, view } = await show(local);
      const asked = () => call.mock.calls.filter(([name]) => name === "trusted-device-requests").length;
      await act(async () => undefined);
      expect(asked()).toBe(1);
      await act(async () => {
        change("background");
        jest.advanceTimersByTime(2 * DEVICE_POLL_MS);
      });
      expect(asked()).toBe(1);
      await act(async () => change("active"));
      expect(asked()).toBe(2);
      await act(async () => void jest.advanceTimersByTime(DEVICE_POLL_MS));
      expect(asked()).toBe(3);
      await view.unmount();
      jest.advanceTimersByTime(DEVICE_POLL_MS);
      expect(asked()).toBe(3);
    } finally {
      jest.useRealTimers();
      AppState.currentState = initial;
    }
  });
});
