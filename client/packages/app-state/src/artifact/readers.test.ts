import type { Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { describe, expect, it, vi } from "vitest";
import { canvasReaders, watchReaders } from "./readers.ts";

type Asked = Pick<Client, "call">;

describe("canvas readers", () => {
  const client = (answers: Record<string, unknown>) =>
    ({
      call: async (name: string) => {
        if (!(name in answers)) throw new Error("offline");
        return answers[name];
      },
    }) as unknown as Asked;
  it("asks for this canvas, or for a new one", async () => {
    const c = client({ "artifact-access": { readers: 3 }, access: { level: 4, new_readers: 5 } });
    expect(await canvasReaders(c, "t")).toBe(3);
    expect(await canvasReaders(c)).toBe(5);
  });
  it("is unknown on an older server or without a connection", async () => {
    expect(await canvasReaders(client({ access: { level: 4 } }))).toBeUndefined();
    expect(await canvasReaders(client({}), "t")).toBeUndefined();
  });
});

/** A watch whose answers come when told, and in the order told. */
function setup() {
  const waiting: ((n: number | undefined) => void)[] = [];
  const client = { call: () => new Promise((done) => waiting.push((n) => done({ new_readers: n }))) } as unknown as Asked;
  let tell: (e?: ChangeEvent) => void = () => undefined;
  const stopped = vi.fn();
  const said: (number | undefined)[] = [];
  const watch = watchReaders(
    {
      client,
      onChange: (f) => {
        tell = f;
        return stopped;
      },
    },
    (n) => said.push(n),
  );
  const answer = async (i: number, n: number | undefined) => {
    waiting[i]?.(n);
    await new Promise((done) => setTimeout(done, 0));
  };
  return { watch, waiting, said, stopped, answer, change: (kind?: string) => tell(kind ? ({ kind } as ChangeEvent) : undefined) };
}

describe("following who can read a canvas", () => {
  it("counts again when access changes or changes were missed, and not for the rest", () => {
    const s = setup();
    s.change("post.added");
    expect(s.waiting).toHaveLength(1);
    s.change("access.changed");
    s.change("machine.changed");
    s.change();
    expect(s.waiting).toHaveLength(4);
  });

  it("ignores an older answer that comes last, and any after stopping", async () => {
    const s = setup();
    s.change("access.changed");
    await s.answer(1, 4);
    await s.answer(0, 0);
    expect(s.said).toEqual([4]);
    s.change("access.changed");
    s.watch.stop();
    await s.answer(2, 9);
    expect(s.said).toEqual([4]);
    expect(s.stopped).toHaveBeenCalled();
  });

  it("stops a publish that more can read than the screen said, once", async () => {
    const s = setup();
    await s.answer(0, 0);
    const first = s.watch.confirm();
    const refused = expect(first).rejects.toThrow("1 agent session can read this now, not 0. Press Publish again to continue.");
    await s.answer(1, 1);
    await refused;
    expect(s.said).toEqual([0, 1]);
    const again = s.watch.confirm();
    await s.answer(2, 1);
    await again;
  });

  it("lets a publish through when fewer can read it, or the server can't say", async () => {
    const s = setup();
    await s.answer(0, 3);
    for (const [i, n] of [2, undefined, 5].entries()) {
      const ok = s.watch.confirm();
      await s.answer(i + 1, n);
      await ok;
    }
  });
});
