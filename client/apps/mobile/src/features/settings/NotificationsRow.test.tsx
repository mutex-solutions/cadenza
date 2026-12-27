import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { systemLimit } from "../../native/notifications";
import { screenReaderProblems } from "../../test/a11y";
import { aSource, shellOf } from "../../test/shellSources";
import { NotificationsRow } from "./NotificationsRow";

jest.mock("../../native/notifications", () => ({ systemLimit: jest.fn() }));

const HOME = aSource("http://cz.local", "Home");
const WORK = aSource("https://work.example", "Work");

/** The row on a phone signed in to these, with notifications on for some. */
async function show(signedIn: (typeof HOME)[], on: (typeof HOME)[]) {
  const { shell, Wrapper } = shellOf([HOME, WORK], { signedIn: signedIn.map((s) => s.id) });
  Object.assign(shell.store, {
    notifyKept: async (id: string) => ({ record: on.some((s) => s.id === id) ? "registered" : null, answer: null }),
  });
  const onOpen = jest.fn();
  await render(<NotificationsRow onOpen={onOpen} />, { wrapper: Wrapper });
  return onOpen;
}

beforeEach(() => void jest.mocked(systemLimit).mockResolvedValue(null));

describe("NotificationsRow", () => {
  it("says Off or On with one source, and opens its notifications in one press", async () => {
    const onOpen = await show([HOME], []);
    await fireEvent.press(await screen.findByRole("button", { name: "Notifications, Off" }));
    expect(onOpen).toHaveBeenCalledWith(HOME.id);
    await screen.unmount();
    await show([HOME], [HOME]);
    expect(await screen.findByRole("button", { name: "Notifications, On" })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says for how many of several, and lets the person pick one", async () => {
    const onOpen = await show([HOME, WORK], [WORK]);
    await fireEvent.press(await screen.findByRole("button", { name: "Notifications, On for 1 of 2 sources" }));
    expect(onOpen).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Home, Off" })).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Work, On" }));
    expect(onOpen).toHaveBeenCalledWith(WORK.id);
  });

  it("doesn't say On while the system stops them", async () => {
    jest.mocked(systemLimit).mockResolvedValue({ blocked: true, why: "" });
    await show([HOME], [HOME]);
    expect(await screen.findByRole("button", { name: "Notifications, Off: iOS doesn't allow them" })).toBeTruthy();
  });

  it("says why also before they were ever on, once only the phone's settings help", async () => {
    jest.mocked(systemLimit).mockResolvedValue({ blocked: true, why: "" });
    await show([HOME], []);
    expect(await screen.findByRole("button", { name: "Notifications, Off: iOS doesn't allow them" })).toBeTruthy();
  });

  it.each([[[]], [[HOME]]])("calls a permission nobody was asked for Off, not refused", async (on) => {
    jest.mocked(systemLimit).mockResolvedValue({ blocked: true, why: "", canAsk: true, untouched: true });
    await show([HOME], on);
    expect(await screen.findByRole("button", { name: "Notifications, Off" })).toBeTruthy();
  });

  it("isn't there before a sign-in", async () => {
    await show([], []);
    expect(screen.queryByTestId("notifications-row")).toBeNull();
  });
});
