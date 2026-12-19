import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, renderHook, screen } from "@testing-library/react-native";
import { NewPill, useNewItems } from "./NewPill";

describe("useNewItems", () => {
  it("counts rows that arrive while scrolled down, and clears at the top or after 5 s", async () => {
    jest.useFakeTimers();
    const { result, rerender } = await renderHook((p: { ids: string[]; y: number }) => useNewItems(p.ids, p.y), {
      initialProps: { ids: ["a"], y: 0 },
    });
    await rerender({ ids: ["b", "a"], y: 0 });
    expect(result.current.count).toBe(0);
    await rerender({ ids: ["b", "a"], y: 400 });
    await rerender({ ids: ["c", "d", "b", "a"], y: 400 });
    expect(result.current.count).toBe(2);
    await act(async () => {
      jest.advanceTimersByTime(5000);
    });
    expect(result.current.count).toBe(0);
    jest.useRealTimers();
  });
});

describe("NewPill", () => {
  it("says how many and scrolls up on tap", async () => {
    const onPress = jest.fn();
    await render(<NewPill count={1} onPress={onPress} />);
    await fireEvent.press(screen.getByText("1 new artifact"));
    expect(onPress).toHaveBeenCalled();
  });
});

describe("useEaseIn", () => {
  it("animates the next layout when rows arrive, not on the first load or when rows go", async () => {
    const { LayoutAnimation } = jest.requireActual<typeof import("react-native")>("react-native");
    const spy = jest.spyOn(LayoutAnimation, "configureNext").mockImplementation(() => undefined);
    const { useEaseIn } = jest.requireActual<typeof import("./LibraryScreen")>("./LibraryScreen");
    const { rerender } = await renderHook((p: { ids: string[] }) => useEaseIn(p.ids), { initialProps: { ids: ["a"] } });
    expect(spy).not.toHaveBeenCalled();
    await rerender({ ids: ["b", "a"] });
    expect(spy).toHaveBeenCalledTimes(1);
    await rerender({ ids: ["a"] });
    expect(spy).toHaveBeenCalledTimes(1);
    spy.mockRestore();
  });
});
