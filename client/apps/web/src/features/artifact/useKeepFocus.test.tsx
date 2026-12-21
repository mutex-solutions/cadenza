import { act, render, screen, waitFor } from "@testing-library/react";
import { useRef, useState } from "react";
import { describe, expect, it } from "vitest";
import { useKeepFocus } from "./useKeepFocus.ts";

function Page({ on = true, dialog = false }: { on?: boolean; dialog?: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const title = useRef<HTMLHeadingElement>(null);
  const [card, setCard] = useState(true);
  const [more, setMore] = useState(false);
  useKeepFocus(root, title, on);
  return (
    <div ref={root}>
      <h1 ref={title} tabIndex={-1}>
        Title
      </h1>
      {card && (
        <button type="button" onClick={() => setCard(false)}>
          Approve
        </button>
      )}
      <button type="button" onClick={() => setMore(true)}>
        More
      </button>
      {more && <p>A new version arrived</p>}
      {dialog && <div role="dialog" aria-label="Share" />}
    </div>
  );
}

const press = (name: string) => {
  const b = screen.getByRole("button", { name });
  act(() => b.focus());
  act(() => b.click());
};
const title = () => screen.getByRole("heading", { level: 1 });

describe("keeping focus on the page", () => {
  it("gives focus to the title when what had it goes away", async () => {
    render(<Page />);
    press("Approve");
    await waitFor(() => expect(document.activeElement).toBe(title()));
  });

  it("leaves focus alone when the page changes around it", async () => {
    render(<Page />);
    press("More");
    await screen.findByText("A new version arrived");
    await act(async () => undefined);
    expect(document.activeElement).toBe(screen.getByRole("button", { name: "More" }));
  });

  it("never takes focus the reader didn't have in the artifact", async () => {
    render(<Page />);
    act(() => screen.getByRole("button", { name: "Approve" }).click());
    await act(async () => undefined);
    expect(document.activeElement).toBe(document.body);
  });

  it("waits while a dialog is open or the artifact isn't loaded", async () => {
    const { unmount } = render(<Page dialog />);
    press("Approve");
    await act(async () => undefined);
    expect(document.activeElement).toBe(document.body);
    unmount();
    render(<Page on={false} />);
    press("Approve");
    await act(async () => undefined);
    expect(document.activeElement).toBe(document.body);
  });
});
