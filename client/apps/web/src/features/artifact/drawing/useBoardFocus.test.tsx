import { renderHook } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { useBoardFocus } from "./useBoardFocus.ts";

afterEach(() => document.body.replaceChildren());

/** The choice about kept changes is made; `focused` has the focus then. Where it is afterwards. */
function chosen(focused?: HTMLElement) {
  const board = document.createElement("div");
  board.innerHTML = '<div class="excalidraw-container" tabindex="0"></div>';
  document.body.append(board, ...(focused ? [focused] : []));
  const { result, rerender } = renderHook(({ resume }) => useBoardFocus(resume), { initialProps: { resume: true } });
  result.current.board.current = board;
  focused?.focus();
  rerender({ resume: false });
  return document.activeElement;
}

it("the board has the focus once the choice before it is made", () => {
  expect(chosen()?.className).toBe("excalidraw-container");
});

it("the board leaves the focus where you put it meanwhile", () => {
  const field = document.createElement("input");
  expect(chosen(field)).toBe(field);
});
