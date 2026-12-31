import { beforeEach, expect, it, jest } from "@jest/globals";
import { onSettingsSaved } from "@cadenza/app-state";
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

it("a press on a page that is behind gives way also when the server can't be read just then", async () => {
  const { store, home } = phone;
  const page = (await store.notifySettings("home")).seen;
  chosenElsewhere("nothing");
  await readNotifySettings(store, "home", home.client);
  home.at.down = true;
  await oweNotifySettings(store, "home", { shows: "everything", publish: false }, home.client, page);
  await expect(sendNotifySettings(store, "home", home.client, { shows: "everything" }, page)).rejects.toThrow("Can't reach");
  home.at.down = false;
  await sendNotifySettings(store, "home", home.client);
  expect(home.at.settings).toMatchObject({ shows: "nothing", shows_rev: 6, publish: false });
  expect(await store.notifySettings("home")).toEqual({ seen: home.at.settings });
});

it("a second tap that waits goes over this phone's own first one", async () => {
  const { store, home } = phone;
  const real = home.call.getMockImplementation()!;
  let second: Promise<unknown> | undefined;
  const page = (await store.notifySettings("home")).seen;
  home.call.mockImplementation(async (name, o) => {
    const said = (await real(name, o)) as typeof home.at.settings;
    if (name !== "notification-settings-change") return said;
    // Pressed while the first is on its way, before the page shows it.
    second ??= oweNotifySettings(store, "home", { shows: "everything" }, home.client, page);
    await second;
    return (home.at.settings = { ...said, shows_rev: said.shows_rev! + 1 });
  });
  await sendNotifySettings(store, "home", home.client, { shows: "nothing" }, page);
  expect(home.at.settings).toMatchObject({ shows: "nothing", shows_rev: 6 });
  await sendNotifySettings(store, "home", home.client);
  expect(home.at.settings).toMatchObject({ shows: "everything", shows_rev: 7 });
  // Pressed once more on that same page: all choices since are this phone's own.
  await sendNotifySettings(store, "home", home.client, { shows: "nothing" }, page);
  await oweNotifySettings(store, "home", { shows: "who" }, home.client, page);
  await sendNotifySettings(store, "home", home.client);
  expect(home.at.settings).toMatchObject({ shows: "who", shows_rev: 9 });
});

it("says that a choice came too late also when the other settings can't be saved, and those go on waiting", async () => {
  const { store, home } = phone;
  const page = (await store.notifySettings("home")).seen;
  chosenElsewhere("nothing");
  await oweNotifySettings(store, "home", { publish: false });
  home.call.mockImplementationOnce(async () => home.at.settings);
  home.call.mockImplementationOnce(async () => {
    throw new ApiError("offline", "Can't reach the server", 0);
  });
  const late = await sendNotifySettings(store, "home", home.client, { shows: "everything" }, page).catch((e: unknown) => e);
  expect(cameTooLate(late)).toBe(true);
  expect((await store.notifySettings("home")).owed).toEqual({ publish: false });
  await sendNotifySettings(store, "home", home.client);
  expect(home.at.settings).toMatchObject({ shows: "nothing", publish: false });
});

it("keeps the page's number only as long as the choice it came with waits", async () => {
  const { store, home } = phone;
  const page = (await store.notifySettings("home")).seen;
  await oweNotifySettings(store, "home", { shows: "everything", publish: false }, home.client, page);
  chosenElsewhere("nothing");
  await readNotifySettings(store, "home", home.client);
  // Or the page would show the newer settings under the older number, and call the next press too late.
  expect(await store.notifySettings("home")).toEqual({ seen: home.at.settings, owed: { publish: false } });
});

it("a tap that waits behind this phone's own save still gives way to a choice its page never showed", async () => {
  const { store, home } = phone;
  const page = (await store.notifySettings("home")).seen;
  // Another device chose "Who and where" again: the page is behind and looks the same.
  chosenElsewhere("who");
  const real = home.call.getMockImplementation()!;
  let second: Promise<unknown> | undefined;
  home.call.mockImplementation(async (name, o) => {
    const said = (await real(name, o)) as typeof home.at.settings;
    if (name !== "notification-settings-change") return said;
    second ??= oweNotifySettings(store, "home", { shows: "everything" }, home.client, page);
    await second;
    return (home.at.settings = { ...said, shows_rev: said.shows_rev! + 1 });
  });
  await sendNotifySettings(store, "home", home.client, { shows: "nothing" }, page);
  await sendNotifySettings(store, "home", home.client);
  expect(home.at.settings).toMatchObject({ shows: "nothing", shows_rev: 7 });
  expect(await store.notifySettings("home")).toEqual({ seen: home.at.settings });
});

it.each([
  ["a choice to show less", { shows: "nothing" as const }],
  ["another setting", { publish: false }],
])("a choice somebody made while this phone sent %s is not this phone's own", async (_, first) => {
  const { store, home } = phone;
  const page = (await store.notifySettings("home")).seen;
  const real = home.call.getMockImplementation()!;
  let second: Promise<unknown> | undefined;
  home.call.mockImplementation(async (name, o) => {
    if (name !== "notification-settings-change") return real(name, o);
    // Another device chose "No names" just before this arrived; the server numbers each choice, this phone's after it.
    if (!second) chosenElsewhere("nothing");
    const { shows_rev: _, ...body } = o?.body ?? {};
    const said = (await real(name, { body })) as typeof home.at.settings;
    // Pressed on the same page while that was on its way.
    second ??= oweNotifySettings(store, "home", { shows: "everything" }, home.client, page);
    await second;
    return body.shows ? (home.at.settings = { ...said, shows_rev: said.shows_rev! + 1 }) : said;
  });
  await sendNotifySettings(store, "home", home.client, first, page);
  await sendNotifySettings(store, "home", home.client);
  expect(home.at.settings.shows).toBe("nothing");
  const late = await sendNotifySettings(store, "home", home.client, { shows: "everything" }, page).catch((e: unknown) => e);
  expect(cameTooLate(late)).toBe(true);
  expect(home.at.settings.shows).toBe("nothing");
});

it.each([
  ["a switch", { publish: false }],
  ["No names", { shows: "nothing" as const }],
])("after Everything was saved and %s was not, sync waits for its next round", async (_, failed) => {
  const { store, home } = phone;
  const heard = jest.fn();
  onSettingsSaved(home.client, heard);
  const real = home.call.getMockImplementation()!;
  let sent = 0;
  home.call.mockImplementation(async (name, o) => {
    if (name === "notification-settings-change" && sent++) throw new Error("offline");
    return real(name, o);
  });
  const first = sendNotifySettings(store, "home", home.client, { shows: "everything" });
  const second = sendNotifySettings(store, "home", home.client, failed);
  await Promise.allSettled([first, second]);
  expect(home.at.settings.shows).toBe("everything");
  expect(heard).not.toHaveBeenCalled();
});
