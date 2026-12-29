import { beforeEach, expect, it, jest } from "@jest/globals";
import { ApiError } from "@cadenza/app-transport";
import { aNotifyPhone, type NotifyPhone } from "../test/notifyPhone";
import { cameTooLate, oweNotifySettings, readNotifySettings, sendNotifySettings } from "./notifySettings";

jest.mock("../native/notifications", () => ({
  enableNotifications: jest.fn(),
  disableNotifications: jest.fn(),
  ensureNotifications: jest.fn(),
  onTestArrived: jest.fn(),
  openPhoneSettings: jest.fn(),
  pushProblem: jest.fn(),
  systemLimit: jest.fn(),
}));

let phone: NotifyPhone;
const changes = () =>
  phone.home.call.mock.calls.filter(([name]) => name === "notification-settings-change").map(([, o]) => (o as { body: object }).body);

beforeEach(async () => {
  phone = aNotifyPhone();
  await phone.store.setDevice("home", { deviceId: "d1", route: "relay" });
  phone.home.at.settings.shows_rev = 5;
  await readNotifySettings(phone.store, "home", phone.home.client);
});

it("says with a choice to show more which one it was made on, and gives way to one made meanwhile", async () => {
  const { store, home } = phone;
  await oweNotifySettings(store, "home", { shows: "everything" });
  const real = home.call.getMockImplementation()!;
  home.call.mockImplementation(async (name, o) => {
    if (name !== "notification-settings-change") return real(name, o);
    // Another device chose "No names" while this was on its way.
    home.at.settings = { ...home.at.settings, shows: "nothing", shows_rev: 6 };
    throw new ApiError("conflict", "changed meanwhile", 409, undefined, undefined, { reason: "stale" });
  });
  await expect(sendNotifySettings(store, "home", home.client)).rejects.toThrow("changed meanwhile");
  expect(changes()).toEqual([{ shows: "everything", private_titles: false, shows_rev: 5 }]);
  await sendNotifySettings(store, "home", home.client);
  expect(changes()).toHaveLength(1);
  expect((await store.notifySettings("home")).owed).toBeUndefined();
});

it("gives way also when the choice made meanwhile is the one that was there before", async () => {
  const { store, home } = phone;
  const real = home.call.getMockImplementation()!;
  let refused = 0;
  home.call.mockImplementation(async (name, o) => {
    if (name !== "notification-settings-change" || refused++) return real(name, o);
    // Another device chose "Who and where" again while this was on its way.
    home.at.settings = { ...home.at.settings, shows_rev: 6 };
    throw new ApiError("conflict", "changed meanwhile", 409, undefined, undefined, { reason: "stale" });
  });
  await oweNotifySettings(store, "home", { shows: "everything", publish: false });
  await expect(sendNotifySettings(store, "home", home.client, { shows: "everything" })).rejects.toThrow("changed meanwhile");
  await sendNotifySettings(store, "home", home.client);
  expect(home.at.settings).toMatchObject({ shows: "who", publish: false });
  expect((await store.notifySettings("home")).owed).toBeUndefined();
});

it.each([
  ["to show less goes on waiting", { shows: "nothing" as const }, 6, "nothing"],
  ["to show more goes on waiting where nobody chose since the server got its number", { shows: "everything" as const }, 1, "everything"],
  ["to show more gives way where somebody chose since the server got its number", { shows: "everything" as const }, 2, "who"],
])("a choice %s", async (_, change, rev, shows) => {
  const { store, home } = phone;
  if (rev < 5) {
    delete home.at.settings.shows_rev;
    await readNotifySettings(store, "home", home.client);
  }
  await oweNotifySettings(store, "home", change);
  home.at.settings = { ...home.at.settings, shows_rev: rev };
  await sendNotifySettings(store, "home", home.client);
  expect(home.at.settings.shows).toBe(shows);
});

/** Another device chose this at the server. */
const chosenElsewhere = (shows: "nothing" | "who") => {
  const { at } = phone.home;
  at.settings = { ...at.settings, shows, shows_rev: at.settings.shows_rev! + 1 };
};

it("a press to show more on a page that is behind gives way to the newer choice, also later", async () => {
  const { store, home } = phone;
  const page = (await store.notifySettings("home")).seen;
  chosenElsewhere("nothing");
  // The phone may have read the newer choice when the press comes, before the page shows it.
  await readNotifySettings(store, "home", home.client);
  await oweNotifySettings(store, "home", { shows: "everything", publish: false });
  const late = await sendNotifySettings(store, "home", home.client, { shows: "everything" }, page).catch((e: unknown) => e);
  expect(cameTooLate(late)).toBe(true);
  expect(home.at.settings).toMatchObject({ shows: "nothing", shows_rev: 6, publish: false });
  expect(await store.notifySettings("home")).toEqual({ seen: home.at.settings });
  await sendNotifySettings(store, "home", home.client);
  expect(changes()).toEqual([{ publish: false }]);
});

it("a press refused by the server is not kept, and what the server has instead is", async () => {
  const { store, home } = phone;
  const page = (await store.notifySettings("home")).seen;
  home.call.mockImplementationOnce(async () => home.at.settings);
  home.call.mockImplementationOnce(async () => {
    chosenElsewhere("nothing");
    throw new ApiError("conflict", "changed", 409, undefined, undefined, { reason: "stale", notifications: home.at.settings });
  });
  await oweNotifySettings(store, "home", { shows: "everything" });
  await expect(sendNotifySettings(store, "home", home.client, { shows: "everything" }, page)).rejects.toThrow("changed");
  expect(await store.notifySettings("home")).toEqual({ seen: home.at.settings });
  await sendNotifySettings(store, "home", home.client);
  expect(changes()).toEqual([{ shows: "everything", private_titles: false, shows_rev: 5 }]);
});

it("quick taps on the same page are this phone's own, until somebody else chooses", async () => {
  const { store, home } = phone;
  const real = home.call.getMockImplementation()!;
  home.call.mockImplementation(async (name, o) => {
    const said = (await real(name, o)) as typeof home.at.settings;
    if (name !== "notification-settings-change") return said;
    return (home.at.settings = { ...said, shows_rev: said.shows_rev! + 1 });
  });
  const page = (await store.notifySettings("home")).seen;
  const tap = (shows: "nothing" | "who" | "everything") => sendNotifySettings(store, "home", home.client, { shows }, page);
  await Promise.all([tap("nothing"), tap("who"), tap("everything")]);
  expect(home.at.settings).toMatchObject({ shows: "everything", shows_rev: 8 });
  chosenElsewhere("nothing");
  await expect(tap("everything")).rejects.toThrow("Not saved. Try again.");
  expect(home.at.settings.shows).toBe("nothing");
  // Less is never too late.
  chosenElsewhere("who");
  await tap("nothing");
  expect(home.at.settings.shows).toBe("nothing");
});

it("sends a choice pressed now also where the server has it, so an older one on its way comes too late", async () => {
  phone.home.at.settings = { ...phone.home.at.settings, shows: "nothing" };
  await sendNotifySettings(phone.store, "home", phone.home.client, { shows: "nothing" });
  expect(changes()).toEqual([{ shows: "nothing", shows_rev: 5 }]);
});
