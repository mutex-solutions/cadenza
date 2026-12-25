import { expect, it, jest } from "@jest/globals";
import { renderHook } from "@testing-library/react-native";
import { useScrollBack } from "./useScrollBack";

it("scrolls back once enough is drawn, and only once", async () => {
  const place = { y: 700 };
  const to = jest.fn();
  const { result } = await renderHook(() => useScrollBack(place, to));
  const at = result.current;
  at.onLayout(800);
  at.onScroll(0);
  at.onSize(900);
  expect(to).not.toHaveBeenCalled();
  // What the empty screen says is not where you were.
  expect(place.y).toBe(700);
  at.onSize(3000);
  at.onSize(3100);
  expect(to.mock.calls).toEqual([[700]]);
  at.onScroll(720);
  expect(place.y).toBe(720);
});

it("leaves you where you scrolled yourself meanwhile", async () => {
  const to = jest.fn();
  const { result } = await renderHook(() => useScrollBack({ y: 700 }, to));
  result.current.onLayout(800);
  result.current.onDrag();
  result.current.onSize(3000);
  expect(to).not.toHaveBeenCalled();
});
