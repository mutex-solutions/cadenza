import { describe, expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { useFullScreen } from "./useFullScreen";

describe("useFullScreen", () => {
  it("shows the top in full screen and scrolls back to the reader's place after", async () => {
    const { result } = await renderHook(() => useFullScreen());
    const scrollTo = jest.fn();
    result.current.scroll.current = { scrollTo } as never;
    result.current.onScroll(420);
    // The artifact growing on its own moves nothing.
    result.current.onContentSizeChange();
    expect(scrollTo).not.toHaveBeenCalled();

    await act(() => result.current.set(true));
    result.current.onScroll(0);
    result.current.onContentSizeChange();
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 0, animated: false });

    await act(() => result.current.set(false));
    result.current.onScroll(0);
    result.current.onContentSizeChange();
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 420, animated: false });
    result.current.onContentSizeChange();
    expect(scrollTo).toHaveBeenCalledTimes(2);
  });
});
