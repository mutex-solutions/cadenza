import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Profiler } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { Dialog } from "./Dialog.tsx";

afterEach(cleanup);

it("closes only the dialog on top with Escape, then the one under it", () => {
  const under = vi.fn();
  const over = vi.fn();
  const both = (list: boolean) => (
    <>
      <Dialog title="Comment" onClose={under}>
        <textarea />
      </Dialog>
      {list && (
        <Dialog title="Attach an artifact" onClose={over}>
          <input />
        </Dialog>
      )}
    </>
  );
  const { rerender } = render(both(true));
  fireEvent.keyDown(screen.getByRole("dialog", { name: "Attach an artifact" }), { key: "Escape", isComposing: true });
  expect(over).not.toHaveBeenCalled();
  fireEvent.keyDown(screen.getByRole("dialog", { name: "Attach an artifact" }), { key: "Escape" });
  expect([over.mock.calls.length, under.mock.calls.length]).toEqual([1, 0]);
  rerender(both(false));
  fireEvent.keyDown(screen.getByRole("dialog", { name: "Comment" }), { key: "Escape" });
  expect([over.mock.calls.length, under.mock.calls.length]).toEqual([1, 1]);
});

it("closes with an Escape pressed the moment it is on the page", () => {
  const close = vi.fn();
  render(
    <Profiler id="shown" onRender={() => fireEvent.keyDown(document.body, { key: "Escape" })}>
      <Dialog title="Share" onClose={close}>
        <input />
      </Dialog>
    </Profiler>,
  );
  expect(close).toHaveBeenCalledOnce();
});
