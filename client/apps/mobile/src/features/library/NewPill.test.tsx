import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, renderHook, screen } from "@testing-library/react-native";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { libItem } from "../../test/library";
import { NewPill, useNewItems } from "./NewPill";

const at = (id: string, updated_at: number) => ({ ...libItem(id), updated_at });

describe("useNewItems", () => {
  it("counts rows that arrive while scrolled down, and keeps the count until you're back at the top", async () => {
    jest.useFakeTimers();
    const a = at("a", 100);
    const { result, rerender } = await renderHook((p: { items: LibraryItem[]; y: number }) => useNewItems(p.items, p.y), {
      initialProps: { items: [a], y: 0 },
    });
    await rerender({ items: [at("b", 200), a], y: 0 });
    expect(result.current.count).toBe(0);
    await rerender({ items: [at("b", 200), a], y: 400 });
    await rerender({ items: [at("c", 300), at("d", 300), at("b", 200), a], y: 400 });
    expect(result.current.count).toBe(2);
    await act(async () => {
      jest.advanceTimersByTime(60_000);
    });
    expect(result.current.count).toBe(2);
    await rerender({ items: [at("c", 300), at("d", 300), at("b", 200), a], y: 0 });
    expect(result.current.count).toBe(0);
    jest.useRealTimers();
  });
  it("does not count an older page loading as you scroll", async () => {
    const { result, rerender } = await renderHook((p: { items: LibraryItem[]; y: number }) => useNewItems(p.items, p.y), {
      initialProps: { items: [at("a", 500)], y: 900 },
    });
    await rerender({ items: [at("a", 500), at("old1", 100), at("old2", 90)], y: 900 });
    expect(result.current.count).toBe(0);
  });
  it("does not count the rows a search or a filter brings", async () => {
    type P = { items: LibraryItem[]; y: number; settling: boolean };
    const { result, rerender } = await renderHook((p: P) => useNewItems(p.items, p.y, p.settling), {
      initialProps: { items: [at("a", 100)], y: 400, settling: false },
    });
    await rerender({ items: [at("a", 100)], y: 400, settling: true });
    await rerender({ items: [at("found", 300), at("a", 100)], y: 400, settling: true });
    await rerender({ items: [at("found", 300), at("a", 100)], y: 400, settling: false });
    expect(result.current.count).toBe(0);
    await rerender({ items: [at("live", 400), at("found", 300), at("a", 100)], y: 400, settling: false });
    expect(result.current.count).toBe(1);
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
