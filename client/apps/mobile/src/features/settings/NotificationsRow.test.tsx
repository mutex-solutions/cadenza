import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { systemLimit } from "../../native/notifications";
import { screenReaderProblems } from "../../test/a11y";
import { aSource, shellOf } from "../../test/shellSources";
import { fakeClient } from "../../test/source";
import { NotificationsRow } from "./NotificationsRow";

jest.mock("../../native/notifications", () => ({
  ensureNotifications: jest.fn(async () => undefined),
  pushProblem: jest.fn(async () => null),
  systemLimit: jest.fn(),
}));

const HOME = aSource("http://cz.local", "Home");
const WORK = aSource("https://work.example", "Work");

/** The row on a phone signed in to these, with notifications on for some, before any server answers. */
async function show(signedIn: (typeof HOME)[], on: (typeof HOME)[]) {
  const { client } = fakeClient({ "notification-settings": () => new Promise(() => undefined) });
  const { shell, Wrapper } = shellOf([HOME, WORK], { signedIn: signedIn.map((s) => s.id), client });
  Object.assign(shell.store, {
    notifyKept: async (id: string) => ({ record: on.some((s) => s.id === id) ? "registered" : null, answer: null }),
  });
  const onOpen = jest.fn();
  await render(<NotificationsRow onPress={onOpen} testID="row" />, { wrapper: Wrapper });
  return onOpen;
}

beforeEach(() => void jest.mocked(systemLimit).mockResolvedValue(null));

// Every word it can say: notifications/NotificationsScreen.test.tsx, "the row in Settings".
describe("NotificationsRow", () => {
  it("says what the phone knows before any server answers, and opens the page in one press, also with several sources", async () => {
    const onOpen = await show([HOME, WORK], [WORK]);
    await fireEvent.press(await screen.findByRole("button", { name: "Notifications, 1 of 2 on" }));
    expect(onOpen).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it.each([[[]], [[HOME]]])("says that the system blocks them, also before they were ever on", async (on) => {
    jest.mocked(systemLimit).mockResolvedValue({ blocked: true, why: "" });
    await show([HOME], on);
    expect(await screen.findByRole("button", { name: "Notifications, Blocked" })).toBeTruthy();
  });

  it.each([[[]], [[HOME]]])("calls a permission nobody was asked for Off, not refused", async (on) => {
    jest.mocked(systemLimit).mockResolvedValue({ blocked: true, why: "", canAsk: true, untouched: true });
    await show([HOME], on);
    expect(await screen.findByRole("button", { name: "Notifications, Off" })).toBeTruthy();
  });

  it("says Off where nobody is signed in", async () => {
    await show([], []);
    expect(await screen.findByRole("button", { name: "Notifications, Off" })).toBeTruthy();
  });
});
