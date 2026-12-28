// What people come to Notifications for, pressed from the library through the real app and its menu. Each
// press is counted.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import App from "../../../../App";
import { fakeSync } from "../../../test/artifact";
import { aNotifyPhone, type NotifyPhone } from "../../../test/notifyPhone";
import { aSource, shellOf } from "../../../test/shellSources";
import { textAt } from "../../../test/textSize";

let mockPhone: NotifyPhone;
let mockSources: object;
jest.mock(
  "react-native-safe-area-context",
  () => jest.requireActual<{ default: object }>("react-native-safe-area-context/jest/mock").default,
);
jest.mock("../../../native/notifications", () => ({
  canNotify: jest.fn(async () => false),
  enableNotifications: jest.fn(),
  disableNotifications: jest.fn(),
  ensureNotifications: jest.fn(),
  onTestArrived: jest.fn(),
  openPhoneSettings: jest.fn(),
  pushProblem: jest.fn(),
  systemLimit: jest.fn(),
  testsShown: jest.fn(async () => []),
}));
jest.mock("../../../native/secureStore", () => ({
  secureStore: { getItemAsync: async () => null, setItemAsync: async () => undefined, deleteItemAsync: async () => undefined },
}));
jest.mock("../../../native/sourceStore", () => ({
  get sourceStore() {
    return mockPhone.store;
  },
}));
jest.mock("../../../native/badge", () => ({ setAppBadge: () => undefined }));
jest.mock("../../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../../native/photos", () => ({ pickPhotos: jest.fn(), pickMedia: jest.fn() }));
jest.mock("../../../native/disk", () => ({ sourceDisk: () => undefined }));
jest.mock("../../../native/licences", () => ({ licencesText: async () => "" }));
jest.mock("../../../native/editorPage", () => ({ editorPage: async () => "" }));
jest.mock("../../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../../note/notes", () => jest.requireActual<typeof import("../../../test/noteMocks")>("../../../test/noteMocks").notesModule);
jest.mock("../../artifact/ArtifactScreen", () => ({ ArtifactScreen: () => null }));
jest.mock("../../../app/useSources", () => ({ useSources: () => mockSources }));
jest.mock("../../../app/useInstallCheck", () => ({ useInstallCheck: () => true }));
jest.mock("../../../app/useIncoming", () => ({ useIncoming: () => undefined }));
jest.mock("../../../app/useSettingsSync", () => ({ useSettingsSync: () => undefined }));
jest.mock("../../../app/useForgetPeople", () => ({ useForgetPeople: () => undefined }));
jest.mock("../../../app/useOwedSignOuts", () => ({ useOwedSignOuts: () => undefined }));
jest.mock("../../../app/useWelcomeChoice", () => ({ useWelcomeChoice: () => [false, () => undefined] }));
jest.mock("../../../app/useLinkOpener", () => ({ useLinkOpener: () => ({ open: () => undefined }) }));
// The library's rows are not what is pressed here; its card about notifications is.
jest.mock("../../library/LibraryScreen", () => ({
  LibraryScreen: () => {
    const { NotifyCard } = jest.requireActual<typeof import("../../library/NotifyCard")>("../../library/NotifyCard");
    return jest.requireActual<typeof import("react")>("react").createElement(NotifyCard);
  },
}));

const HOME = aSource("http://homelab.local", "homelab");
const WORK = aSource("https://work.example", "Work");
const settle = (ms = 0) => act(async () => void (await jest.advanceTimersByTimeAsync(ms)));
let presses: number;
const press = async (what: Parameters<typeof fireEvent.press>[0]) => {
  presses++;
  await fireEvent.press(what);
  await settle(500);
};
const toggle = (name: string) => screen.getByRole("switch", { name });

/** The app on a phone where these sources are signed in and on, at the library. */
async function start(list = [HOME]) {
  for (const s of list) {
    const there = s === HOME ? mockPhone.home : mockPhone.work;
    await mockPhone.store.setDevice(s.id, { deviceId: s.name, route: "relay", relayServer: s === HOME ? "relay-home" : "relay-work" });
    there.at.phones.add(s.name);
  }
  const { shell } = shellOf(list, { signedIn: list.map((s) => s.id) });
  const sources = { ...shell.sources, modes: {} };
  for (const s of list)
    Object.assign(sources.conns[s.id]!, { sync: fakeSync(), client: (s === HOME ? mockPhone.home : mockPhone.work).client });
  mockSources = sources;
  presses = 0;
  await render(<App />);
  await settle();
}
async function toNotifications() {
  await press(screen.getByTestId("library-more"));
  await press(screen.getByTestId("menu-notifications"));
}

beforeEach(() => {
  jest.useFakeTimers({ now: Date.UTC(2026, 11, 28, 5) });
  textAt(1);
  mockPhone = aNotifyPhone();
});
afterEach(() => {
  jest.useRealTimers();
  textAt(2);
});

it("quiet at night: the row is the switch, then its times open and take any minute", async () => {
  await start([HOME, WORK]);
  await toNotifications();
  await press(toggle("Quiet hours"));
  expect(presses).toBe(3);
  await press(screen.getByRole("button", { name: "Quiet hours, 22:00–07:00" }));
  await fireEvent.changeText(screen.getByLabelText("From"), "22:15");
  await fireEvent.changeText(screen.getByLabelText("Until"), "22:15");
  expect(screen.getByText("Choose two different times")).toBeTruthy();
  expect(screen.getByTestId("sheet-done")).toBeDisabled();
  await fireEvent.changeText(screen.getByLabelText("Until"), "6:4");
  expect(screen.getByText("Use 24-hour time, like 22:00")).toBeTruthy();
  await fireEvent.changeText(screen.getByLabelText("Until"), "06:45");
  await press(screen.getByTestId("sheet-done"));
  expect(screen.getByRole("button", { name: "Quiet hours, 22:15–06:45" })).toBeTruthy();
  for (const { at } of [mockPhone.home, mockPhone.work])
    expect(at.settings.quiet).toMatchObject({ on: true, start: "22:15", end: "06:45" });
});

it("stop everything: the menu then says Off, and nothing asks for them again in the library", async () => {
  await start([HOME, WORK]);
  await toNotifications();
  await press(toggle("Allow notifications"));
  expect(presses).toBe(3);
  expect([mockPhone.home.at.phones.size, mockPhone.work.at.phones.size]).toEqual([0, 0]);
  await press(screen.getByRole("button", { name: "Back" }));
  expect(screen.queryByTestId("notify-card")).toBeNull();
  await press(screen.getByTestId("library-more"));
  expect(screen.getByTestId("menu-notifications").props.accessibilityLabel).toBe("Notifications, Off");
});

it("why did I get nothing: a test, whose result stands in the button and in Recent", async () => {
  await start();
  await toNotifications();
  await press(screen.getByTestId("notify-test"));
  expect(presses).toBe(3);
  await settle(1500);
  await mockPhone.arrive("relay-home");
  await settle();
  expect(screen.getByTestId("notify-test").props.accessibilityLabel).toBe("Arrived in 2\u00a0s");
  await press(screen.getByRole("button", { name: "Recent, 1" }));
  expect(screen.getByLabelText("Test, Just now")).toBeTruthy();
});
