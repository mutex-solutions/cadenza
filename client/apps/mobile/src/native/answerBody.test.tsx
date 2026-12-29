// Expo's own fetch, as the app carries it, on the small file that takes the place of its web streams
// (metro/leaveOut.js). Every test also runs on Expo's streams: the app must not notice the difference.
import { arrivingText } from "../lib/arrivingText";
import { afterAll, beforeAll, beforeEach, describe, expect, it, jest } from "@jest/globals";

type Listener = (...args: unknown[]) => void;
const mockNative: { answers: MockAnswer[]; body: Promise<string> } = { answers: [], body: Promise.resolve("") };

/** The phone's side of an answer: it reads the body by itself and sends events only to a stream somebody reads. */
class MockAnswer {
  listeners = new Map<string, Set<Listener>>();
  cancels = 0;
  /** Ends a read that waits, and any later one, when the request is cancelled. */
  cancel: () => void = () => undefined;
  cancelled = new Promise<never>((_, reject) => {
    this.cancel = () => {
      this.cancels++;
      reject(new Error("request cancelled"));
    };
  });
  constructor() {
    mockNative.answers.push(this);
    this.cancelled.catch(() => undefined); // nobody may be reading
  }
  get _rawHeaders() {
    return [["content-type", "application/json"]];
  }
  get status() {
    return 200;
  }
  addListener(event: string, l: Listener) {
    this.listeners.set(event, (this.listeners.get(event) ?? new Set()).add(l));
  }
  removeListener(event: string, l: Listener) {
    this.listeners.get(event)?.delete(l);
  }
  removeAllListeners(event: string) {
    this.listeners.delete(event);
  }
  emit(event: string, ...args: unknown[]) {
    for (const l of [...(this.listeners.get(event) ?? [])]) l(...args);
  }
  async startStreaming() {
    return null;
  }
  wholeBody() {
    return Promise.race([mockNative.body, this.cancelled]);
  }
  text() {
    return this.wholeBody();
  }
  async arrayBuffer() {
    return new TextEncoder().encode(await this.wholeBody()).buffer;
  }
}

jest.mock("expo/build/winter/fetch/ExpoFetchModule", () => ({
  ExpoFetchModule: {
    get NativeResponse() {
      return MockAnswer;
    },
    NativeRequest: class {
      cancel: () => void;
      constructor(answer: MockAnswer) {
        this.cancel = () => answer.cancel();
      }
      start = async () => undefined;
    },
  },
}));

const NAMES = ["ReadableStream", "WritableStream", "TransformStream"] as const;
const globals = globalThis as unknown as Record<string, unknown>;
const before = NAMES.map((name) => [name, globals[name]] as const);
/** Each puts its streams in place when it is loaded, as at the start of the app. */
const STREAMS = {
  "the small file": () => void jest.requireActual("../../metro/empty/streams.js"),
  "Expo's streams": () => void jest.requireActual("expo/virtual/streams.js"),
};

/** Expo's fetch on the streams that `load` puts in place, for the tests of one describe; an answer says {"a":1}. */
function fetchOn(load: () => void): typeof globalThis.fetch {
  let fetch: typeof globalThis.fetch;
  beforeAll(() => {
    jest.isolateModules(load); // again, also when Jest's own setup loaded it before
    expect(globals.ReadableStream).not.toBe(before[0]?.[1]);
  });
  beforeEach(() => {
    mockNative.answers = [];
    mockNative.body = Promise.resolve('{"a":1}');
    fetch = (jest.requireActual("expo/build/winter/fetch/fetch") as { fetch: typeof globalThis.fetch }).fetch;
  });
  afterAll(() => {
    for (const [name, value] of before) globals[name] = value;
  });
  return (...args) => fetch(...args);
}

describe.each(Object.entries(STREAMS))("an answer from a server, with %s", (_name, load) => {
  const fetch = fetchOn(load);

  it("is read whole in each way the app reads one", async () => {
    expect(await (await fetch("https://a.test")).text()).toBe('{"a":1}');
    expect(await (await fetch("https://a.test")).json()).toEqual({ a: 1 });
    expect((await (await fetch("https://a.test")).arrayBuffer()).byteLength).toBe(7);
    const blob = jest.spyOn(globalThis, "Blob").mockImplementation(((parts: ArrayBuffer[]) => ({ size: parts[0]?.byteLength })) as never);
    try {
      expect(await (await fetch("https://a.test")).blob()).toMatchObject({ size: 7 });
    } finally {
      blob.mockRestore();
    }
  });

  it("is read as it arrives where the app needs only its start, or waits for a long one", async () => {
    const res = await fetch("https://a.test");
    const heard = jest.fn();
    const text = arrivingText(res, { heard });
    const native = mockNative.answers.at(-1);
    for (const piece of ["ab", "cd"]) native?.emit("didReceiveResponseData", new TextEncoder().encode(piece));
    native?.emit("didComplete");
    native?.emit("readyForJSFinalization");
    expect(await text).toBe("abcd");
    expect(heard).toHaveBeenCalledTimes(2);
  });

  it("is locked while it is read, and is read only once", async () => {
    const res = await fetch("https://a.test");
    expect([res.bodyUsed, res.body?.locked]).toEqual([false, false]);
    const reading = res.text();
    expect([res.bodyUsed, res.body?.locked]).toEqual([true, true]);
    expect(() => res.body?.getReader()).toThrow(TypeError);
    await reading;
    await expect(res.text()).rejects.toThrow(/already used/);
  });

  it("ends with the phone's own error when the connection breaks", async () => {
    const res = await fetch("https://a.test");
    mockNative.body = Promise.reject(new Error("connection lost"));
    await expect(res.text()).rejects.toThrow("connection lost");
  });

  it("can be stopped before and while it is read, and late events of the phone do no harm", async () => {
    mockNative.body = new Promise(() => undefined); // the server never finishes
    for (const readFirst of [true, false]) {
      const stop = new AbortController();
      const res = await fetch("https://a.test", { signal: stop.signal });
      const reading = readFirst ? res.text() : undefined;
      stop.abort();
      const native = mockNative.answers.at(-1);
      expect(native?.cancels).toBe(1);
      await expect(reading ?? res.text()).rejects.toThrow("request cancelled");
      native?.emit("didReceiveResponseData", new Uint8Array(1));
      native?.emit("didFailWithError", "late");
      native?.emit("didComplete");
      native?.emit("readyForJSFinalization");
    }
  });

  it("may end by itself after it was read", async () => {
    const res = await fetch("https://a.test");
    await res.text();
    mockNative.answers.at(-1)?.emit("didComplete");
    mockNative.answers.at(-1)?.emit("readyForJSFinalization");
    expect(res.bodyUsed).toBe(true);
  });

  it("follows a request with words, bytes or a form", async () => {
    const form = new FormData();
    form.append("a", "1");
    for (const body of ["words", new Uint8Array(2), new Uint8Array(2).buffer, new URLSearchParams("a=1"), form]) {
      expect((await fetch("https://a.test", { method: "POST", body })).status).toBe(200);
    }
  });
});
