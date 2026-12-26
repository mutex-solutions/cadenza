import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { aSource, shellOf } from "../test/shellSources";
import { fakeClient } from "../test/source";
import { useArrivals } from "./useArrivals";

const HOSTED = aSource("https://hosted.test", "Hosted");
const LINK = "https://hosted.test/s/plan1234";
const items = [
  { id: "c1", from: { id: "o1", handle: "mai", name: "Mai Tran" }, state: "accepted", kind: "post", title: "Plan", link: LINK },
];

async function heard(
  kind: string,
  registered: boolean,
  others: ReturnType<typeof aSource>[] = [],
  came: object[] = items,
  at = Date.now(),
) {
  const { client, call } = fakeClient({ shared: { items: came } });
  const { shell, sources, Wrapper } = shellOf([HOSTED, ...others], { signedIn: [HOSTED.id], client });
  if (registered) Object.assign(shell.store, { getDevice: async () => ({ deviceId: "d1" }) });
  let tell: (id: string, kind: string, e: object) => void = () => undefined;
  Object.assign(sources, { onChange: (f: typeof tell) => ((tell = f), () => undefined) });
  const open = jest.fn();
  await renderHook(() => useArrivals(open), { wrapper: Wrapper });
  await act(async () => {
    tell(HOSTED.id, kind, { seq: 1, kind, ref: "c1", at });
    await jest.advanceTimersByTimeAsync(1000);
  });
  return { shell, call, open };
}

describe("useArrivals", () => {
  beforeEach(() => void jest.useFakeTimers());
  afterEach(() => void jest.useRealTimers());

  it("says who shared what, and Open opens the copy in the app", async () => {
    const { shell, open } = await heard("copy.shared", false);
    expect(shell.news).toHaveBeenCalledWith("Mai Tran shared “Plan” with you", expect.any(Function));
    (jest.mocked(shell.news).mock.lastCall?.[1] as () => void)();
    expect(open).toHaveBeenCalledWith(LINK);
  });

  it("says on which source, when there are several", async () => {
    const { shell } = await heard("copy.shared", false, [aSource("https://home.test", "Home")]);
    expect(shell.news).toHaveBeenCalledWith("Mai Tran shared “Plan” with you on Hosted", expect.any(Function));
  });

  it("opens an artifact somebody opened to you itself by its id", async () => {
    const at = Date.now();
    const mai = { id: "o1", handle: "mai", name: "Mai Tran" };
    const own = { id: "c1", what: "original", role: "edit", from: mai, state: "accepted", kind: "post", title: "Plan", created_at: at };
    const { shell, open } = await heard("shared.changed", false, [], [own], at);
    expect(shell.news).toHaveBeenCalledWith("Mai Tran shared “Plan” with you", expect.any(Function));
    (jest.mocked(shell.news).mock.lastCall?.[1] as () => void)();
    expect(shell.nav).toHaveBeenCalledWith({ type: "open", source: HOSTED.id, id: "c1" });
    expect(open).not.toHaveBeenCalled();
  });

  it("stays quiet where this phone gets the source's notifications", async () => {
    const { shell, call } = await heard("copy.shared", true);
    expect(shell.news).not.toHaveBeenCalled();
    expect(call).not.toHaveBeenCalled();
  });

  it("says nothing of other changes", async () => {
    expect((await heard("share.requested", false)).shell.news).not.toHaveBeenCalled();
  });
});
