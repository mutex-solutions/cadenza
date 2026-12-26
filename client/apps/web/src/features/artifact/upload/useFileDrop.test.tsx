import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useFileDrop } from "./useFileDrop.ts";

const file = new File(["x"], "shot.png", { type: "image/png" });

function put(kind: "paste" | "drop", taken: boolean) {
  const e = new Event(kind, { bubbles: true, cancelable: true });
  const data = { files: [file], types: ["Files"] };
  Object.assign(e, { clipboardData: data, dataTransfer: data });
  const place = document.createElement("div");
  document.body.append(place);
  if (taken) place.addEventListener(kind, (x) => x.preventDefault());
  place.dispatchEvent(e);
  place.remove();
}

describe.each(["paste", "drop"] as const)("files that arrive by %s", (kind) => {
  it("are offered for upload anywhere on the page", () => {
    const take = vi.fn();
    renderHook(() => useFileDrop(take));
    put(kind, false);
    expect(take).toHaveBeenCalledExactlyOnceWith([file]);
  });

  it("are left alone when the page took them, as a canvas does with a picture", () => {
    const take = vi.fn();
    renderHook(() => useFileDrop(take));
    put(kind, true);
    expect(take).not.toHaveBeenCalled();
  });
});

it("shows no cover over a form that takes files itself, and one beside it", () => {
  const form = document.createElement("form");
  form.setAttribute("data-takes-files", "");
  let under: Element = form;
  document.elementsFromPoint = () => [under];
  const { result } = renderHook(() => useFileDrop(vi.fn()));
  const drag = () => {
    const e = new Event("dragover", { cancelable: true });
    Object.assign(e, { dataTransfer: { types: ["Files"], files: [] } });
    act(() => void window.dispatchEvent(e));
  };
  drag();
  expect(result.current).toBe(false);
  under = document.body;
  drag();
  expect(result.current).toBe(true);
});
