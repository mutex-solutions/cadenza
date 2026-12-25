import { describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import type { LibraryRow } from "@cadenza/app-state";
import { libItem } from "../../test/library";
import { useBringIntoView } from "./useBringIntoView";

const rows: LibraryRow[] = ["a", "b", "c"].map((id) => ({
  kind: "item",
  key: `home/${id}`,
  sourceId: "home",
  item: libItem(id),
  showSource: false,
}));

async function setup() {
  const list = { scrollToIndex: jest.fn(), scrollToOffset: jest.fn() };
  const { result, rerender } = await renderHook((p: { rows: LibraryRow[] }) => useBringIntoView({ current: list }, p.rows), {
    initialProps: { rows },
  });
  return { list, result, rerender };
}

describe("useBringIntoView", () => {
  it("scrolls to the row once", async () => {
    const { list, result, rerender } = await setup();
    await act(() => result.current.bring({ source: "home", id: "c" }));
    expect(list.scrollToIndex).toHaveBeenCalledWith(expect.objectContaining({ index: 2 }));
    await rerender({ rows: [...rows].reverse() });
    await act(() => result.current.onDrawn());
    expect(list.scrollToIndex).toHaveBeenCalledTimes(1);
  });
  it("goes near a row that isn't drawn yet, tries again when more is drawn, and gives up in the end", async () => {
    const { list, result } = await setup();
    list.scrollToIndex.mockImplementation(() => result.current.onFailed({ index: 2, averageItemLength: 80 }));
    await act(() => result.current.bring({ source: "home", id: "c" }));
    expect(list.scrollToOffset).toHaveBeenCalledWith({ offset: 160, animated: false });
    for (let i = 0; i < 20; i++) await act(() => result.current.onDrawn());
    expect(list.scrollToIndex).toHaveBeenCalledTimes(6);
  });
  it("stops when you touch the list", async () => {
    const { list, result } = await setup();
    list.scrollToIndex.mockImplementation(() => result.current.onFailed({ index: 2, averageItemLength: 80 }));
    await act(() => result.current.bring({ source: "home", id: "c" }));
    await act(() => result.current.stop());
    await act(() => result.current.onDrawn());
    expect(list.scrollToIndex).toHaveBeenCalledTimes(1);
  });
  it("goes to the top for a row that isn't listed", async () => {
    const { list, result } = await setup();
    await act(() => result.current.bring({ source: "home", id: "hidden" }));
    expect(list.scrollToOffset).toHaveBeenCalledWith({ offset: 0, animated: true });
    expect(list.scrollToIndex).not.toHaveBeenCalled();
  });
});
