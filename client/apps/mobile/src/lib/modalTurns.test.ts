import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LOST_MS, ModalTurns, SLIDE_MS, type Turn } from "./modalTurns";

beforeEach(() => void vi.useFakeTimers());
afterEach(() => void vi.useRealTimers());

function world() {
  const turns = new ModalTurns();
  const did: string[] = [];
  const sheet = (name: string, above?: Turn) =>
    turns.join({
      above,
      show: (open) => did.push(`${open ? "+" : "-"}${name}`),
      lost: () => did.push(`lost ${name}`),
      gaveUp: () => did.push(`gave up ${name}`),
    });
  /** What was done since it was last asked. */
  const said = async () => {
    await vi.advanceTimersByTimeAsync(0);
    return did.splice(0).join(" ");
  };
  return { turns, sheet, did: said };
}

describe("the turns of sheets on iOS", () => {
  it.each([true, false])("closes one before it opens the next, whichever React tells of first (%s)", async (closesFirst) => {
    const { sheet, did } = world();
    const [menu, share] = [sheet("menu"), sheet("share")];
    menu.want(true);
    expect(await did()).toBe("+menu");
    menu.shown();
    if (closesFirst) menu.want(false);
    share.want(true);
    menu.want(false);
    expect(await did()).toBe("-menu");
    menu.gone();
    expect(await did()).toBe("+share");
  });
  it("closes a sheet only once it is there, and what is drawn in it first", async () => {
    const { sheet, did } = world();
    const answer = sheet("answer");
    const picker = sheet("picker", answer);
    answer.want(true);
    picker.want(true);
    expect(await did()).toBe("+answer");
    answer.shown();
    expect(await did()).toBe("+picker");
    answer.want(false);
    expect(await did()).toBe("");
    picker.shown();
    expect(await did()).toBe("-picker");
    picker.gone();
    expect(await did()).toBe("-answer");
  });
  it("gives a sheet that left React's tree while open the time to slide away", async () => {
    const { sheet, did } = world();
    const [share, agents] = [sheet("share"), sheet("agents")];
    share.want(true);
    await did();
    share.shown();
    share.leave();
    agents.want(true);
    await vi.advanceTimersByTimeAsync(SLIDE_MS - 1);
    expect(await did()).toBe("");
    await vi.advanceTimersByTimeAsync(1);
    expect(await did()).toBe("+agents");
  });
  it("goes on when iOS never says that a sheet went, and takes its view away", async () => {
    const { sheet, did } = world();
    const [menu, share] = [sheet("menu"), sheet("share")];
    menu.want(true);
    await did();
    menu.shown();
    menu.want(false);
    share.want(true);
    expect(await did()).toBe("-menu");
    await vi.advanceTimersByTimeAsync(LOST_MS);
    expect(await did()).toBe("lost menu +share");
  });
  it("opens a dropped sheet once more, then gives it up", async () => {
    const { sheet, did } = world();
    const share = sheet("share");
    share.want(true);
    await vi.advanceTimersByTimeAsync(4 * LOST_MS);
    expect(await did()).toBe("+share -share lost share +share gave up share -share lost share");
  });
});

describe("screens of the system on iOS", () => {
  const screen = () => {
    let close = () => undefined as void;
    const open = vi.fn(() => new Promise<string>((done) => (close = () => done("picked"))));
    return { open, close: () => close() };
  };
  it("open once the sheet before them has gone, and hold the next sheet back until they have", async () => {
    const { turns, sheet, did } = world();
    const [add, upload] = [sheet("add"), sheet("upload")];
    const files = screen();
    add.want(true);
    await did();
    add.shown();
    const picked = turns.system(files.open);
    add.want(false);
    expect(await did()).toBe("-add");
    expect(files.open).not.toHaveBeenCalled();
    add.gone();
    await did();
    expect(files.open).toHaveBeenCalledTimes(1);
    files.close();
    expect(await picked).toBe("picked");
    upload.want(true);
    expect(await did()).toBe("");
    await vi.advanceTimersByTimeAsync(SLIDE_MS);
    expect(await did()).toBe("+upload");
  });
  it("don't hold sheets back for ever when one never says that it closed", async () => {
    const { turns, sheet, did } = world();
    void turns.system(screen().open);
    await did();
    sheet("menu").want(true);
    expect(await did()).toBe("");
    await vi.advanceTimersByTimeAsync(LOST_MS);
    expect(await did()).toBe("+menu");
  });
});
