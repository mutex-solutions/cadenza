import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { noteMocks, secureStoreModule } from "../test/noteMocks";
import { CACHE, GROUP, sharedFilesOn as on, sharedFolder } from "../test/sharedFolder";

const id = (n: number) => `0F8FAD5B-D9CB-469F-A165-70867728950${n}`;
const file = (path: string, name = "Plan.pdf") => ({ uri: `file://${path}`, name, type: "application/pdf" });
/** One as the share extension names it to the app. */
const shared = (n: number, ext = "pdf", name?: string) => file(`/private${GROUP}/${id(n)}.${ext}`, name);
const settled = () => new Promise<void>((r) => setImmediate(r));
const left = () => [...sharedFolder.files].sort();
const DAY = 24 * 60 * 60 * 1000;

/** What iOS and the app keep in the group's folder themselves, and files elsewhere. */
const OTHERS = [
  `${GROUP}/.com.apple.mobile_container_manager.metadata.plist`,
  `${GROUP}/Library/Preferences/group.solutions.mutex.cadenza.plist`,
  `${GROUP}/Library/${id(8)}.pdf`,
  `${GROUP}/holiday.jpg`,
  `/var/mobile/Documents/${id(9)}.pdf`,
].sort();

beforeEach(() => {
  sharedFolder.reset(...OTHERS);
  noteMocks.reset();
});

describe("iOS: a shared file's copy", () => {
  it("is deleted once nothing needs it, and nothing beside it", async () => {
    const files = on("ios");
    sharedFolder.files.add(`${GROUP}/${id(1)}.pdf`).add(`${GROUP}/${id(2)}.pdf`);
    const letGo = files.hold([shared(1)]);
    await settled();
    expect(left()).toContain(`${GROUP}/${id(1)}.pdf`);
    letGo();
    await settled();
    expect(left()).toEqual([...OTHERS, `${GROUP}/${id(2)}.pdf`].sort());
  });

  it("goes with the second copy of a screenshot and the picture of a video", async () => {
    const files = on("ios");
    const screenshot = `screenshot_${id(3)}.png`;
    for (const ext of ["MOV", "webm"]) {
      const video = `${id(2)}.${ext}`;
      const thumbnail = `${btoa(video).replace("==", "")}.jpg`;
      for (const f of [`${id(1)}.png`, screenshot, video, thumbnail]) sharedFolder.files.add(`${GROUP}/${f}`);
      files.hold([shared(1, "png", screenshot), shared(2, ext)])();
      await settled();
      expect(left()).toEqual(OTHERS);
    }
  });

  it("stays while an upload or the same share handed over again still needs it", async () => {
    const files = on("ios");
    sharedFolder.files.add(`${GROUP}/${id(1)}.pdf`);
    const sheet = files.hold([shared(1)]);
    const upload = files.hold([shared(1)]);
    sheet();
    sheet();
    await settled();
    expect(left()).toContain(`${GROUP}/${id(1)}.pdf`);
    upload();
    const again = files.hold([shared(1)]);
    await settled();
    expect(left()).toContain(`${GROUP}/${id(1)}.pdf`);
    again();
    await settled();
    expect(left()).toEqual(OTHERS);
  });

  it("is never taken for a file from anywhere else", async () => {
    const files = on("ios");
    files.hold(OTHERS.map((f) => file(f)))();
    files.hold([file(`${GROUP}/../../../Documents/${id(9)}.pdf`), file(`${GROUP}/${id(1)}.x/../holiday.jpg`)])();
    await settled();
    expect(left()).toEqual(OTHERS);
  });

  it("left behind goes a week after the app first saw it, whatever date the file has", async () => {
    const files = on("ios");
    const copies = [`${id(1)}.pdf`, `screenshot_${id(2)}.png`, `${btoa(`${id(3)}.MOV`).replace("==", "")}.jpg`];
    for (const f of copies) sharedFolder.files.add(`${GROUP}/${f}`);
    await files.sweep(0);
    await files.sweep(7 * DAY - 1);
    expect(left()).toHaveLength(OTHERS.length + 3);
    // Shared just now: also when the extension is still writing it.
    sharedFolder.files.add(`${GROUP}/${id(4)}.pdf`);
    await files.sweep(7 * DAY);
    expect(left()).toEqual([...OTHERS, `${GROUP}/${id(4)}.pdf`].sort());
    expect(noteMocks.flags.get("cadenza.shared-seen")).toBe(JSON.stringify({ [`${id(4)}.pdf`]: 7 * DAY }));
    await files.sweep(14 * DAY);
    expect(left()).toEqual(OTHERS);
  });

  it("left behind stays while an upload needs it, and when the phone can't say how long it was there", async () => {
    const files = on("ios");
    sharedFolder.files.add(`${GROUP}/${id(1)}.pdf`);
    await files.sweep(0);
    const letGo = files.hold([shared(1)]);
    await files.sweep(8 * DAY);
    expect(left()).toContain(`${GROUP}/${id(1)}.pdf`);
    noteMocks.flags.set("cadenza.shared-seen", "{broken");
    await files.sweep(9 * DAY);
    letGo();
    await settled();
    expect(left()).toEqual(OTHERS);
  });

  it("that comes while the app is open has its week from then on", async () => {
    const files = on("ios");
    await files.sweep(0);
    sharedFolder.files.add(`${GROUP}/${id(1)}.pdf`);
    await files.arrived(DAY);
    // The app ended with it, and starts again.
    const later = on("ios");
    await later.sweep(8 * DAY - 1);
    expect(left()).toContain(`${GROUP}/${id(1)}.pdf`);
    await later.sweep(8 * DAY);
    expect(left()).toEqual(OTHERS);
  });

  it("is dated by one at a time: a share during the sweep keeps its own date", async () => {
    const files = on("ios");
    const { getItemAsync, setItemAsync } = secureStoreModule.secureStore;
    const steps: string[] = [];
    let go: () => void = () => undefined;
    const blocked = new Promise<void>((r) => (go = r));
    const get = jest.spyOn(secureStoreModule.secureStore, "getItemAsync").mockImplementation(async (k) => {
      steps.push("read");
      return getItemAsync(k);
    });
    const set = jest.spyOn(secureStoreModule.secureStore, "setItemAsync").mockImplementation(async (k, v) => {
      if (steps.length === 1) await blocked;
      steps.push("written");
      return setItemAsync(k, v);
    });
    sharedFolder.files.add(`${GROUP}/${id(1)}.pdf`);
    const sweep = files.sweep(0);
    await settled();
    sharedFolder.files.add(`${GROUP}/${id(2)}.pdf`);
    const arrived = files.arrived(DAY);
    await settled();
    expect(steps).toEqual(["read"]);
    go();
    await Promise.all([sweep, arrived]);
    get.mockRestore();
    set.mockRestore();
    expect(steps).toEqual(["read", "written", "read", "written"]);
    expect(JSON.parse(noteMocks.flags.get("cadenza.shared-seen") ?? "")).toEqual({ [`${id(1)}.pdf`]: 0, [`${id(2)}.pdf`]: DAY });
  });

  it("that can't be deleted keeps no other from going, and goes with a later sweep", async () => {
    const files = on("ios");
    sharedFolder.files.add(`${GROUP}/${id(1)}.pdf`).add(`${GROUP}/${id(2)}.pdf`);
    await files.sweep(0);
    sharedFolder.onDelete = (path) => {
      if (path.includes(id(1))) throw new Error("busy");
    };
    files.hold([shared(1), shared(2)])();
    await settled();
    expect(left()).toEqual([...OTHERS, `${GROUP}/${id(1)}.pdf`].sort());
    sharedFolder.onDelete = undefined;
    await files.sweep(7 * DAY);
    expect(left()).toEqual(OTHERS);
  });
});

describe("Android: a share's folder in the cache", () => {
  const share = (n: number) => `${CACHE}/shared-in/${id(n).toLowerCase()}`;

  it("goes once nothing needs its files, or after a week; other files of the cache stay", async () => {
    const files = on("android");
    const others = [`${CACHE}/attached/s-home-1/a.pdf`, `${CACHE}/DocumentPicker/${id(5)}.pdf`].sort();
    sharedFolder.reset(...others, `${share(1)}/0`, `${share(1)}/1`, `${share(2)}/0`);
    await files.sweep(0);
    files.hold([file(`${share(1)}/0`), file(`${share(1)}/1`), ...others.map((f) => file(f))])();
    await settled();
    expect(left()).toEqual([...others, `${share(2)}/0`].sort());
    await files.sweep(7 * DAY);
    expect(left()).toEqual(others);
  });

  it("is made new again before another share is taken, as long as something needs its files", async () => {
    const files = on("android");
    sharedFolder.reset(`${share(1)}/0`, `${share(2)}/0`, `${share(3)}/0`);
    const written: string[] = [];
    sharedFolder.onCreate = (path) => {
      written.push(path.slice(0, path.lastIndexOf("/")));
      if (path.startsWith(share(1))) throw new Error("no room");
    };
    files.hold([file(`${share(1)}/0`)]);
    files.hold([file(`${share(2)}/0`)]);
    files.keepFresh();
    expect(written).toEqual([share(1), share(2)]);
    expect(left()).toEqual([`${share(1)}/0`, `${share(2)}/0`, `${share(3)}/0`]);
  });
});
