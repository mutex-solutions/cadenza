import { ApiError, type Client } from "@cadenza/app-transport";
import { afterEach, describe, expect, it, vi } from "vitest";
import { forgetPictures, readPictures, savePictures, sharpChoice } from "./pictures.ts";

type Asker = Pick<Client, "call">;
const server = (answer: () => Promise<unknown>) => ({ call: vi.fn(answer) }) as unknown as Asker;

afterEach(() => void vi.useRealTimers());

describe("sharpChoice", () => {
  it.each([true, false])("is the account's choice (%s), asked once for one upload", async (keep_sharp) => {
    const s = server(async () => ({ keep_sharp }));
    const choice = sharpChoice(s);
    expect(s.call).not.toHaveBeenCalled();
    expect(await Promise.all([choice(), choice()])).toEqual([keep_sharp, keep_sharp]);
    expect(s.call).toHaveBeenCalledTimes(1);
  });

  it("follows a choice changed since the last upload", async () => {
    let keep_sharp = false;
    const s = server(async () => ({ keep_sharp }));
    expect(await sharpChoice(s)()).toBe(false);
    keep_sharp = true;
    expect(await sharpChoice(s)()).toBe(true);
  });

  it("is smaller on a server from before the choice", async () => {
    expect(await sharpChoice(server(() => Promise.reject(new ApiError("not_found", "no such API call", 404))))()).toBe(false);
  });

  it("keeps the picture sharp when it can't be asked, unless it was smaller the last time", async () => {
    const offline = () => Promise.reject(new ApiError("offline", "Can't reach the server", 0));
    expect(await sharpChoice(server(offline))()).toBe(true);
    const answers = [async () => ({ keep_sharp: false }), offline];
    const s = server(() => answers.shift()!());
    await sharpChoice(s)();
    expect(await sharpChoice(s)()).toBe(false);
  });

  it("doesn't take the last account's choice for the next one's, not even one still on its way", async () => {
    const offline = () => Promise.reject(new ApiError("offline", "Can't reach the server", 0));
    let answer = (_: { keep_sharp: boolean }) => {};
    const answers = [async () => ({ keep_sharp: false }), () => new Promise((ok) => (answer = ok)), offline];
    const s = server(() => answers.shift()!());
    await readPictures(s);
    const late = readPictures(s);
    forgetPictures(s);
    answer({ keep_sharp: false });
    await late;
    expect(await sharpChoice(s)()).toBe(true);
  });

  it("doesn't wait for a server that never answers", async () => {
    vi.useFakeTimers();
    const got = sharpChoice(server(() => new Promise(() => undefined)))();
    await vi.advanceTimersByTimeAsync(5000);
    expect(await got).toBe(true);
  });
});

describe("a choice saved beside a read", () => {
  /** A server whose answers come when the test says so. */
  function slow() {
    const waiting: Record<string, (keep_sharp: boolean) => void> = {};
    const fail: Record<string, () => void> = {};
    const call = (name: string) =>
      new Promise((resolve, reject) => {
        waiting[name] = (keep_sharp) => resolve({ keep_sharp });
        fail[name] = () => reject(new ApiError("offline", "Can't reach the server", 0));
      });
    return { client: { call } as unknown as Asker, waiting, fail };
  }
  const offlineChoice = async (s: ReturnType<typeof slow>) => {
    const got = sharpChoice(s.client)();
    s.fail.pictures!();
    return got;
  };

  it("counts over a read that began before it and is answered after it", async () => {
    const s = slow();
    const read = readPictures(s.client);
    const save = savePictures(s.client, true);
    s.waiting["pictures-set"]!(true);
    await save;
    s.waiting.pictures!(false);
    expect(await read).toBe(true);
    expect(await offlineChoice(s)).toBe(true);
  });

  it("leaves nothing remembered when it fails, not even what was read meanwhile", async () => {
    const s = slow();
    const save = savePictures(s.client, true);
    const read = readPictures(s.client);
    s.waiting.pictures!(false);
    expect(await read).toBe(false);
    s.fail["pictures-set"]!();
    await expect(save).rejects.toThrow("Can't reach the server");
    expect(await offlineChoice(s)).toBe(true);
  });
});
