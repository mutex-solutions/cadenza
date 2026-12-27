import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { AppState } from "react-native";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { S } from "@cadenza/strings";
import { NotAllowed } from "../../lib/notifyAsk";
import type { DeviceRegistration, DeviceRegistrations } from "../../lib/pushRegistration";
import {
  disableNotifications,
  enableNotifications,
  ensureNotifications,
  openPhoneSettings,
  pushProblem,
  systemLimit,
} from "../../native/notifications";
import { fakeClient } from "../../test/source";
import { InSourceWithDevices, memDeviceIds } from "../../test/shellSources";
import { NotificationsSection } from "./NotificationsSection";
import { screenReaderProblems } from "../../test/a11y";

jest.mock("../../native/notifications", () => ({
  enableNotifications: jest.fn(async (_c: unknown, ids: DeviceRegistrations) => ids.set({ deviceId: "d1", route: "expo" })),
  disableNotifications: jest.fn(async (_c: unknown, ids: DeviceRegistrations) => ids.clear()),
  // As the renewal does with a phone that was removed on another device.
  ensureNotifications: jest.fn(async (_c: unknown, ids: DeviceRegistrations) => ids.clear()),
  pushProblem: jest.fn(async () => null),
  openPhoneSettings: jest.fn(async () => undefined),
  systemLimit: jest.fn(async () => null),
}));

/** As systemLimit says it when the permission or the channel is off. */
const BLOCKED = {
  blocked: true,
  why: "Android doesn't let Cadenza notify you. Allow notifications in this phone's settings, then come back.",
};

const NOW = Date.now();
const PHONE = { id: "d1", provider: "expo", name: "Pixel 9", created_at: NOW - 86_400_000, last_ok_at: 0 };
const answers = (devices: unknown[]) => ({
  devices: () => ({ devices }),
  notifications: {
    items: [
      { id: "n1", device: "d1", provider: "expo", title: "Pick a colour", body: "", status: "sent", created_at: NOW },
      { id: "n2", device: "d1", provider: "expo", title: "Review", body: "", status: "failed", error: "bad token", created_at: NOW },
      { id: "n3", device: "", provider: "", title: "Question · laptop", body: "", status: "held", created_at: NOW },
    ],
  },
  "notification-test": {},
});

describe("NotificationsSection", () => {
  it("doesn't promise notifications while the phone's system stops them, and leads to its settings", async () => {
    jest.mocked(systemLimit).mockResolvedValueOnce(BLOCKED);
    const { client } = fakeClient(answers([PHONE]));
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds("d1")}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    await fireEvent.press(await screen.findByRole("button", { name: "Open settings" }));
    expect(openPhoneSettings).toHaveBeenCalledTimes(1);
    expect(screen.getAllByText(/doesn't let Cadenza notify you/)).toHaveLength(1);
    expect(screen.queryByText("Gets a notification when an agent needs you.")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  /** The section on a phone where notifications from the source were never on. */
  const neverOn = async (ids = memDeviceIds()) => {
    const { client } = fakeClient(answers([]));
    await render(
      <InSourceWithDevices client={client} devices={ids}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    return screen.findByRole("switch", { name: /^Notifications on this phone/ });
  };

  it("says why and leads to the phone's settings before they were ever on, once the phone can't ask again", async () => {
    jest.mocked(systemLimit).mockResolvedValueOnce(BLOCKED);
    await neverOn();
    expect(await screen.findByText(BLOCKED.why)).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Open settings" }));
    expect(openPhoneSettings).toHaveBeenCalled();
  });

  it("says why, once, and leads to the phone's settings when the person refuses here", async () => {
    jest
      .mocked(systemLimit)
      .mockResolvedValueOnce({ ...BLOCKED, canAsk: true })
      .mockResolvedValueOnce(BLOCKED);
    jest.mocked(enableNotifications).mockRejectedValueOnce(new NotAllowed(BLOCKED.why));
    const phone = await neverOn();
    // Refused once, somewhere else: the switch still asks, so nothing sends the person away.
    expect(screen.getByText("Notifications are off on this phone.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Open settings" })).toBeNull();
    await fireEvent.press(phone);
    expect(await screen.findByRole("button", { name: "Open settings" })).toBeTruthy();
    expect(screen.getAllByText(BLOCKED.why)).toHaveLength(1);
  });

  it("doesn't call a permission nobody was asked for refused, also where they were on before", async () => {
    const untouched = { blocked: true, why: S.notifications.off, canAsk: true, untouched: true };
    jest.mocked(systemLimit).mockResolvedValueOnce(untouched);
    await neverOn();
    expect(screen.getByText("Notifications are off on this phone.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Open settings" })).toBeNull();
    await screen.unmount();
    jest.mocked(systemLimit).mockResolvedValueOnce(untouched);
    jest.mocked(ensureNotifications).mockImplementationOnce(async () => undefined);
    await neverOn({ ...memDeviceIds(), wanted: async () => true });
    expect(screen.getByText("Notifications are off on this phone.")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Open settings" })).toBeNull();
  });

  it("shows an unavailable build instead of Firebase setup instructions, keeping the log", async () => {
    const { client } = fakeClient(answers([]));
    jest
      .mocked(enableNotifications)
      .mockRejectedValueOnce(
        new Error("Unable to get Firebase Messaging instance. Did you configure `googleServicesFile` path in app config?"),
      );
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds()}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    await fireEvent.press(await screen.findByRole("switch"));
    expect(screen.getByText("Notifications are unavailable in this build.")).toBeTruthy();
    expect(screen.queryByText(/Firebase/)).toBeNull();
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.queryByTestId("notify-test")).toBeNull();
    expect(screen.getByRole("button", { name: /^Delivery log/ })).toBeTruthy();
  });

  it("says it's off, and turns it on", async () => {
    // The server lists the phone once it has registered.
    const server: unknown[] = [];
    const { client } = fakeClient(answers(server));
    const ids = memDeviceIds();
    const save = ids.set;
    ids.set = jest.fn(async (registration: DeviceRegistration) => {
      server.push({ ...PHONE, id: registration.deviceId });
      await save(registration);
    });
    await render(
      <InSourceWithDevices client={client} devices={ids}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText("Notifications are off on this phone.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("switch", { name: /^Notifications on this phone/ }));
    expect((await screen.findByText("Notifications are on.")).props.accessibilityLiveRegion).toBe("polite");
    expect(ids.set).toHaveBeenCalledWith(expect.objectContaining({ deviceId: "d1" }));
    expect(screen.getByRole("switch", { name: /^Notifications on this phone/ }).props.accessibilityState.checked).toBe(true);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("lists this phone and what was sent, and turns off", async () => {
    const { client } = fakeClient(answers([PHONE]));
    const ids = memDeviceIds("d1");
    await render(
      <InSourceWithDevices client={client} devices={ids}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText("3 entries · 1 device")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: /^Delivery log/ }));
    expect(await screen.findByText(/Pixel 9 \(this phone\) · Phone app · added 1 d ago · nothing delivered yet/)).toBeTruthy();
    expect(screen.getByText(/Pick a colour · expo · sent/)).toBeTruthy();
    expect(screen.getByText(/Review · expo · failed: bad token/)).toBeTruthy();
    expect(screen.getByText(/Question · laptop · held ·/)).toBeTruthy();
    await fireEvent.press(screen.getByRole("switch", { name: /^Notifications on this phone/ }));
    expect(await screen.findByText("Notifications are off.")).toBeTruthy();
    expect(ids.current()).toBeNull();
  });

  it("reads the delivery log again when it opens, so pushes sent meanwhile show", async () => {
    const { client, call } = fakeClient(answers([PHONE]));
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds("d1")}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    await screen.findByRole("button", { name: /^Delivery log/ });
    const before = call.mock.calls.filter((c) => c[0] === "notifications").length;
    await fireEvent.press(screen.getByRole("button", { name: /^Delivery log/ }));
    expect(call.mock.calls.filter((c) => c[0] === "notifications").length).toBe(before + 1);
  });

  it("keeps notifications on and shows the error when turning off fails, then retries", async () => {
    const { client } = fakeClient(answers([PHONE]));
    const ids = memDeviceIds("d1");
    jest.mocked(disableNotifications).mockRejectedValueOnce(new PlainError("Offline"));
    await render(
      <InSourceWithDevices client={client} devices={ids}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    await fireEvent.press(await screen.findByRole("switch", { name: /^Notifications on this phone/ }));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(ids.clear).not.toHaveBeenCalled();
    expect(screen.getByRole("switch", { name: /^Notifications on this phone/ }).props.accessibilityState.checked).toBe(true);
    await fireEvent.press(screen.getByRole("switch", { name: /^Notifications on this phone/ }));
    expect(await screen.findByText("Notifications are off.")).toBeTruthy();
    expect(ids.clear).toHaveBeenCalled();
  });

  it("forgets a saved device the server no longer has", async () => {
    const { client } = fakeClient(answers([]));
    const ids = memDeviceIds("gone");
    await render(
      <InSourceWithDevices client={client} devices={ids}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText("Notifications are off on this phone.")).toBeTruthy();
    expect(ids.clear).toHaveBeenCalled();
  });

  it("sends a test, and shows an error when it fails", async () => {
    const { client, call } = fakeClient(answers([PHONE]));
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds("d1")}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    await fireEvent.press(await screen.findByRole("button", { name: /^Send a test/ }));
    expect(await screen.findByText("Sent to at least one device. Check this phone for the alert.")).toBeTruthy();
    expect(call).toHaveBeenCalledWith("notification-test");
    call.mockImplementationOnce(async () => {
      throw new PlainError("No push route");
    });
    await fireEvent.press(screen.getByRole("button", { name: /^Send a test/ }));
    await waitFor(() => expect(screen.getByText("No push route.")).toBeTruthy());
  });

  it("doesn't promise a test on this phone while its notifications are off", async () => {
    const { client } = fakeClient(answers([{ ...PHONE, id: "d2", name: "Chrome" }]));
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds()}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    await fireEvent.press(await screen.findByRole("button", { name: /^Send a test/ }));
    expect(await screen.findByText("Sent to your other devices. This phone has notifications off.")).toBeTruthy();
  });

  it("counts what is in the delivery log, not what arrived", async () => {
    const failed = answers([PHONE]).notifications.items.slice(1, 2);
    const { client } = fakeClient({ ...answers([PHONE]), notifications: { items: failed } });
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds("d1")}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText("1 entry · 1 device")).toBeTruthy();
  });

  it("says why, with no switch or test, when the server can't send to this phone", async () => {
    const why = "This server can't send to phones yet. Ask its owner to turn on the push relay or Firebase.";
    jest.mocked(pushProblem).mockResolvedValueOnce(why);
    const { client } = fakeClient(answers([]));
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds()}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText(why)).toBeTruthy();
    expect(screen.queryByRole("switch", { name: /^Notifications on this phone/ })).toBeNull();
    expect(screen.queryByTestId("notify-test")).toBeNull();
  });

  it("says why on a phone that registered before the server stopped sending, and still lets it turn off", async () => {
    const why = "This server can't send to phones yet. Ask its owner to turn on the push relay or Firebase.";
    jest.mocked(pushProblem).mockResolvedValueOnce(why);
    const { client } = fakeClient(answers([PHONE]));
    const ids = memDeviceIds("d1");
    await render(
      <InSourceWithDevices client={client} devices={ids}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText(why)).toBeTruthy();
    expect(screen.queryByText("Gets a notification when an agent needs you.")).toBeNull();
    // A browser's delivery would read as success for this phone.
    expect(screen.queryByTestId("notify-test")).toBeNull();
    await fireEvent.press(screen.getByRole("switch", { name: /^Notifications on this phone/ }));
    await waitFor(() => expect(ids.current()).toBeNull());
  });

  it("still says a registered phone gets notifications when only its own check of the relay fails: the server sends them", async () => {
    jest.mocked(pushProblem).mockResolvedValueOnce(S.notifications.relayUnreachable);
    const { client } = fakeClient(answers([PHONE]));
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds("d1")}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText("Gets a notification when an agent needs you.")).toBeTruthy();
    expect(screen.queryByText(S.notifications.relayUnreachable)).toBeNull();
    expect(screen.getByTestId("notify-test")).toBeTruthy();
  });

  it("never says on while the phone itself lets nothing through, and says on again once it does", async () => {
    let changed: ((state: string) => void)[] = [];
    const listen = jest.spyOn(AppState, "addEventListener").mockImplementation((_type, f) => {
      changed.push(f as (state: string) => void);
      return { remove: () => (changed = changed.filter((x) => x !== f)) } as unknown as ReturnType<typeof AppState.addEventListener>;
    });
    jest.mocked(systemLimit).mockResolvedValueOnce(BLOCKED);
    const { client } = fakeClient(answers([PHONE]));
    const ids = memDeviceIds("d1");
    await render(
      <InSourceWithDevices client={client} devices={ids}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText(BLOCKED.why)).toBeTruthy();
    const phone = () => screen.getByRole("switch", { name: /^Notifications on this phone/ });
    expect(phone().props.accessibilityState.checked).toBe(false);
    expect(ids.current()).toBe("d1");
    await act(async () => changed.forEach((f) => f("active")));
    expect(await screen.findByText("Gets a notification when an agent needs you.")).toBeTruthy();
    expect(phone().props.accessibilityState.checked).toBe(true);
    listen.mockRestore();
  });

  it("leads to the phone's settings also while the server doesn't have this phone, as after signing in again", async () => {
    jest.mocked(systemLimit).mockResolvedValueOnce(BLOCKED);
    // The renewal does nothing while the phone doesn't allow them.
    jest.mocked(ensureNotifications).mockImplementationOnce(async () => undefined);
    const { client } = fakeClient(answers([]));
    await render(
      <InSourceWithDevices client={client} devices={{ ...memDeviceIds(), wanted: async () => true }}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText(BLOCKED.why)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Open settings" })).toBeTruthy();
    expect(screen.queryByText("Notifications are off on this phone.")).toBeNull();
  });

  it("says when notifications arrive without a sound", async () => {
    jest.mocked(systemLimit).mockResolvedValueOnce({ blocked: false, why: S.notifications.phoneSilences });
    const { client } = fakeClient(answers([PHONE]));
    await render(
      <InSourceWithDevices client={client} devices={memDeviceIds("d1")}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText(S.notifications.phoneSilences)).toBeTruthy();
    expect(screen.getByRole("switch", { name: /^Notifications on this phone/ }).props.accessibilityState.checked).toBe(true);
  });

  it("registers a phone the server lost again, instead of forgetting that it was on", async () => {
    const server: unknown[] = [];
    const { client } = fakeClient(answers(server));
    const ids = memDeviceIds("lost");
    jest.mocked(ensureNotifications).mockImplementationOnce(async (_c, devices) => {
      expect((await devices.get())?.deviceId).toBe("lost");
      server.push({ ...PHONE, id: "d2" });
      await devices.set({ deviceId: "d2" });
    });
    await render(
      <InSourceWithDevices client={client} devices={ids}>
        <NotificationsSection title="Notifications" />
      </InSourceWithDevices>,
    );
    expect(await screen.findByText("Gets a notification when an agent needs you.")).toBeTruthy();
    expect(ids.clear).not.toHaveBeenCalled();
  });
});
