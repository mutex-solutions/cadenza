import { expect, it } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import type { Asked } from "@cadenza/app-state";
import { aQuestion } from "../../../test/artifact";
import { useInView } from "./useInView";

const asked = (id: string): Asked[] => [{ q: aQuestion({ id }), state: "open", n: 1 }] as unknown as Asked[];

it("names no question that isn't in the version any more", async () => {
  const at = { topAt: { current: 0 }, pageAt: { current: 0 }, going: () => false };
  const { result, rerender } = await renderHook((list: Asked[]) => useInView(list, undefined, at, undefined), {
    initialProps: asked("q_1"),
  });
  await act(() => result.current.goTo("q_1"));
  expect(result.current.named).toBe("q_1");
  await rerender(asked("q_2"));
  expect(result.current.named).toBeUndefined();
});
