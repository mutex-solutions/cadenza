import { describe, expect, it, vi } from "vitest";
import { ApiError, PlainError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { Attaching, type AttachHow, type AttachPlace, type PickedFile } from "./attaching.ts";
import { filesText, keptFiles } from "./keptFiles.ts";

const picked = (name: string, more: Partial<PickedFile<string>> = {}): PickedFile<string> => ({
  name,
  size: 10,
  type: "application/pdf",
  source: `bytes of ${name}`,
  ...more,
});
const refOf = (name: string): FileRef => ({ sha256: `sha-${name}`, name, size: 10, type: "application/pdf" });
const HOUR = 3_600_000;
const offline = () => new ApiError("offline", "Can't reach the server.", 0);

/** Uploads that end when the test says so, by file name. */
function setup(how: Partial<AttachHow<string>> = {}) {
  let text: string | undefined;
  const changes: boolean[] = [];
  const place: AttachPlace = {
    read: () => text,
    keep: (files, changed) => {
      text = files;
      changes.push(changed);
    },
  };
  const going = new Map<
    string,
    { done: () => void; fail: (e: unknown) => void; onPart: (n: number) => void; signal: AbortSignal; from: string }
  >();
  const all = new Attaching<string>({
    send: (from, file, { signal, onPart }) =>
      new Promise((resolve, reject) => {
        going.set(file.name, { done: () => resolve(refOf(file.name)), fail: reject, onPart, signal, from });
      }),
    ...how,
  });
  const states = () => all.list(place).map((f) => `${f.name} ${f.state}`);
  return { all, place, going, states, changes, set: (files: string | undefined) => (text = files) };
}
/** Lets every promise that can go on do so. */
const settled = async () => {
  for (let i = 0; i < 12; i++) await Promise.resolve();
};

describe("attached files", () => {
  it("go up at once, with how far they are, and are kept with the words once they are there", async () => {
    const { all, place, going, states, changes } = setup();
    const heard = vi.fn();
    all.subscribe(heard);
    expect(all.add(place, [picked("a.pdf")])).toEqual([]);
    await settled();
    expect(states()).toEqual(["a.pdf up"]);
    going.get("a.pdf")!.onPart(0.5);
    expect(all.list(place)[0]!.part).toBe(0.5);
    const before = heard.mock.calls.length;
    going.get("a.pdf")!.onPart(0.501);
    expect(heard.mock.calls.length).toBe(before);
    going.get("a.pdf")!.done();
    await all.settle(place);
    expect(states()).toEqual(["a.pdf ready"]);
    expect(keptFiles(place.read())[0]!.ref).toEqual(refOf("a.pdf"));
    // That it is up is no change of what the person says.
    expect(changes).toEqual([true, false]);
  });

  it("go up two at a time", async () => {
    const { all, place, going } = setup();
    all.add(place, [picked("a.pdf"), picked("b.pdf"), picked("c.pdf")]);
    await settled();
    expect([...going.keys()]).toEqual(["a.pdf", "b.pdf"]);
    going.get("b.pdf")!.fail(new PlainError("no"));
    await settled();
    expect([...going.keys()]).toEqual(["a.pdf", "b.pdf", "c.pdf"]);
  });

  it("are refused with the reason: a secret, too large, empty, and after the twentieth", () => {
    const { all, place } = setup();
    const refused = all.add(place, [picked(".env"), picked("big.pdf", { size: 26 << 20 }), picked("none.pdf", { size: 0 })]);
    expect(refused).toEqual([
      ".env looks like a secret. Not added.",
      "big.pdf is over 25 MB, the limit for this kind of file. Not added.",
      "none.pdf is empty. Not added.",
    ]);
    expect(place.read()).toBeUndefined();
    const many = Array.from({ length: 23 }, (_, i) => picked(`${i + 1}.pdf`));
    expect(all.add(place, many)).toEqual(["21.pdf, 22.pdf and 23.pdf weren't added: you can attach up to 20 files."]);
    expect(all.list(place)).toHaveLength(20);
  });

  it("say why one failed, and go up again when asked", async () => {
    const { all, place, going, states } = setup();
    all.add(place, [picked("a.pdf")]);
    await settled();
    going.get("a.pdf")!.fail(new PlainError("The file store is full"));
    await settled();
    expect(all.list(place)[0]).toMatchObject({ state: "failed", why: "The file store is full." });
    all.retry(place, all.list(place)[0]!.id);
    await settled();
    expect(states()).toEqual(["a.pdf up"]);
    going.get("a.pdf")!.done();
    await settled();
    expect(states()).toEqual(["a.pdf ready"]);
  });

  it("wait without a connection and are tried again by the next send", async () => {
    const send = vi.fn<AttachHow<string>["send"]>().mockRejectedValueOnce(offline()).mockResolvedValue(refOf("a.pdf"));
    const { all, place, states } = setup({ send });
    all.add(place, [picked("a.pdf")]);
    await settled();
    expect(states()).toEqual(["a.pdf waits"]);
    expect(send).toHaveBeenCalledTimes(1);
    await all.settle(place);
    expect(states()).toEqual(["a.pdf ready"]);
  });

  it("go up by themselves once the connection is back, once each, and only what waited for it", async () => {
    const { all, place, going, states } = setup();
    all.add(place, [picked("a.pdf"), picked("b.pdf")]);
    await settled();
    going.get("a.pdf")!.fail(offline());
    going.get("b.pdf")!.fail(new PlainError("The file store is full"));
    await settled();
    expect(states()).toEqual(["a.pdf waits", "b.pdf failed"]);
    going.clear();
    all.back();
    all.back();
    await settled();
    expect([...going.keys()]).toEqual(["a.pdf"]);
    const send = all.settle(place).catch(() => undefined);
    going.get("a.pdf")!.done();
    await settled();
    expect(states()[0]).toBe("a.pdf ready");
    going.get("b.pdf")!.done();
    await send;
    going.clear();
    all.back();
    await settled();
    expect(going.size).toBe(0);
  });

  it("that the server let go of after a day don't go up by themselves: the send brings them up", async () => {
    const send = vi.fn<AttachHow<string>["send"]>().mockResolvedValue(refOf("a.pdf"));
    const { all, place, set, states } = setup({ send, restore: () => "bytes" });
    set(filesText([{ id: "1", name: "a.pdf", size: 10, type: "application/pdf", ref: refOf("a.pdf"), at: Date.now() - 30 * HOUR }]));
    expect(states()).toEqual(["a.pdf waits"]);
    all.back();
    await settled();
    expect(send).not.toHaveBeenCalled();
    await all.settle(place);
    expect(send).toHaveBeenCalledTimes(1);
  });

  it("go up once more when the connection came back while a dead one was still tried", async () => {
    const { all, place, going, states } = setup();
    all.add(place, [picked("a.pdf")]);
    await settled();
    const sending = all.settle(place);
    const dead = going.get("a.pdf")!;
    all.back();
    dead.fail(offline());
    await settled();
    expect(states()).toEqual(["a.pdf up"]);
    going.get("a.pdf")!.done();
    // The Send that waited for it goes on.
    expect(await sending).toEqual([refOf("a.pdf")]);
  });

  it("hold back a send while one can't go up", async () => {
    const { all, place } = setup({ send: () => Promise.reject(offline()) });
    all.add(place, [picked("a.pdf")]);
    await expect(all.settle(place)).rejects.toMatchObject({
      message: "Can't reach the server.",
      // The words waited for the file, so they never left.
      neverSent: true,
      fix: "Nothing was sent. Your words are kept here.",
    });
  });

  it("stop going up when removed, and leave nothing behind", async () => {
    const drop = vi.fn();
    const { all, place, going, states } = setup({ drop });
    all.add(place, [picked("a.pdf"), picked("b.pdf")]);
    await settled();
    all.remove(place, all.list(place)[0]!.id);
    expect(going.get("a.pdf")!.signal.aborted).toBe(true);
    going.get("a.pdf")!.done();
    await settled();
    expect(states()).toEqual(["b.pdf up"]);
    expect(drop).toHaveBeenCalled();
  });

  it("whose bytes went with the page are named, and take their old place when picked again", async () => {
    const { all, place, set, states, going } = setup();
    set(
      filesText([
        { id: "1", name: "a.pdf", size: 10, type: "application/pdf" },
        { id: "2", ...refOf("b.pdf"), ref: refOf("b.pdf") },
      ]),
    );
    expect(states()).toEqual(["a.pdf gone", "b.pdf ready"]);
    await expect(all.settle(place)).rejects.toThrow("a.pdf didn't finish uploading. Add it again, or remove it");
    all.add(place, [picked("a.pdf")]);
    await settled();
    expect(states()).toEqual(["a.pdf up", "b.pdf ready"]);
    going.get("a.pdf")!.done();
    await all.settle(place);
    expect(states()).toEqual(["a.pdf ready", "b.pdf ready"]);
  });

  it("held on the device are read from there, wait after a restart and go when sent", async () => {
    const send = vi.fn<AttachHow<string>["send"]>().mockResolvedValue(refOf("a.pdf"));
    const first = setup({ send, hold: async (_, f) => `held ${f.id}` });
    first.all.add(first.place, [picked("a.pdf")]);
    await first.all.settle(first.place);
    const { id } = first.all.list(first.place)[0]!;
    expect(send.mock.calls[0]![0]).toBe(`held ${id}`);

    const later = setup({ send, restore: (f) => `held ${f.id}` });
    later.set(filesText([{ id, name: "a.pdf", size: 10, type: "application/pdf" }]));
    expect(later.states()).toEqual(["a.pdf waits"]);
    expect(send).toHaveBeenCalledTimes(1);
    await later.all.settle(later.place);
    expect(later.states()).toEqual(["a.pdf ready"]);
  });

  it("go from where they were picked when the device has no room for a copy", async () => {
    const send = vi.fn<AttachHow<string>["send"]>().mockResolvedValue(refOf("a.pdf"));
    const { all, place } = setup({ send, hold: () => Promise.reject(new PlainError("No space left")) });
    all.add(place, [picked("a.pdf")]);
    await all.settle(place);
    expect(send.mock.calls[0]![0]).toBe("bytes of a.pdf");
  });

  it("whose words move while they go up are ready where the words are now", async () => {
    const { all, place, going, set } = setup();
    let moved: string | undefined;
    const there: AttachPlace = { read: () => moved, keep: (files) => (moved = files) };
    all.add(place, [picked("a.pdf")]);
    await settled();
    moved = place.read() ?? undefined;
    set(undefined);
    expect(all.list(there).map((f) => f.state)).toEqual(["up"]);
    going.get("a.pdf")!.done();
    await all.settle(there);
    expect(all.list(there).map((f) => f.state)).toEqual(["ready"]);
    expect(place.read()).toBeUndefined();
  });

  it("whose words moved and were not shown before they were up are sent again, and never go up for ever", async () => {
    const { all, place, going, set } = setup();
    all.add(place, [picked("a.pdf")]);
    await settled();
    const moved = place.read() ?? undefined;
    set(undefined);
    going.get("a.pdf")!.done();
    await settled();
    set(moved);
    expect(all.list(place).map((f) => f.state)).toEqual(["waits"]);
  });

  it("can be lost with the page until they are up, and not once their words are gone", async () => {
    const { all, place, going, set } = setup();
    expect(all.losable()).toBe(false);
    all.add(place, [picked("a.pdf"), picked("b.pdf")]);
    await settled();
    expect(all.losable()).toBe(true);
    going.get("a.pdf")!.done();
    await settled();
    expect(all.losable()).toBe(true);
    set(undefined);
    expect(all.losable()).toBe(false);
  });

  it("go up again before they are sent when the server let go of them after a day", async () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    try {
      const send = vi.fn<AttachHow<string>["send"]>(async (_, f) => refOf(f.name));
      const { all, place, states } = setup({ send });
      all.add(place, [picked("a.pdf")]);
      await all.settle(place);
      vi.advanceTimersByTime(20 * HOUR);
      expect(states()).toEqual(["a.pdf ready"]);
      vi.advanceTimersByTime(5 * HOUR);
      expect(states()).toEqual(["a.pdf waits"]);
      expect(await all.settle(place)).toEqual([refOf("a.pdf")]);
      expect(send).toHaveBeenCalledTimes(2);
      expect(states()).toEqual(["a.pdf ready"]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("the server let go of and the device has no more are asked for again, unless something uses them already", async () => {
    const { all, place, states, set } = setup();
    const old = { size: 10, type: "application/pdf", at: Date.now() - 25 * HOUR };
    set(
      filesText([
        { ...old, id: "1", name: "a.pdf", ref: refOf("a.pdf") },
        { id: "2", name: "b.pdf", size: 10, type: "application/pdf", ref: refOf("b.pdf") },
      ]),
    );
    expect(states()).toEqual(["a.pdf gone", "b.pdf ready"]);
    await expect(all.settle(place)).rejects.toThrow("a.pdf waited more than a day");
    await expect(all.again(keptFiles(place.read()))).rejects.toThrow("a.pdf waited more than a day");
  });

  it("take the place of the lost one they are picked for, also with another name", async () => {
    const { all, place, set, states } = setup();
    set(filesText(["a.pdf", "b.pdf"].map((name) => ({ id: name, name, size: 10, type: "application/pdf" }))));
    all.add(place, [picked("other.pdf"), picked("more.pdf")], "b.pdf");
    await settled();
    expect(states()).toEqual(["a.pdf gone", "other.pdf up", "more.pdf up"]);
  });

  it("the server doesn't take are not uploaded again", async () => {
    const send = vi.fn<AttachHow<string>["send"]>().mockRejectedValue(new ApiError("invalid", "It is over the 25 MB limit", 400));
    const { all, place } = setup({ send });
    all.add(place, [picked("a.gif", { type: "image/gif" })]);
    await settled();
    expect(all.list(place)[0]).toMatchObject({ state: "failed", refused: true });
    await expect(all.settle(place)).rejects.toThrow("over the 25 MB limit");
    expect(send).toHaveBeenCalledTimes(1);
  });

  it("don't come back into words that were sent or forgotten while they went up", async () => {
    const { all, place, going, set } = setup();
    all.add(place, [picked("a.pdf")]);
    await settled();
    set(undefined);
    going.get("a.pdf")!.done();
    await settled();
    expect(place.read()).toBeUndefined();
  });
});
