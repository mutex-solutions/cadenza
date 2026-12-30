import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { libItem } from "@cadenza/app-state/test/library";
import { ToastView } from "@cadenza/ui-web";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { LibraryRow } from "./LibraryRow.tsx";

const now = Date.now();
const ok = () => ({ body: {} });

function show(extra: Parameters<typeof libItem>[1]) {
  const made = makeServices({ "POST /api/v1/threads/a1/status": ok, "POST /api/v1/artifacts/archived-seen": ok });
  const item = libItem("a1", { title: "Checkout", status: "archived", ...extra });
  renderWith(
    <>
      <ul>
        <li>
          <LibraryRow item={item} compact={false} current={false} tabbable now={now} />
        </li>
      </ul>
      <ToastView toaster={made.services.toaster} />
    </>,
    made.services,
  );
  return made;
}

/** Stands in for the browser's observer; the answer puts the row on screen. */
function observer(): () => void {
  let fire: IntersectionObserverCallback = () => undefined;
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(f: IntersectionObserverCallback) {
        fire = f;
      }
      observe() {}
      disconnect() {}
    },
  );
  return () => fire([{ isIntersecting: true } as IntersectionObserverEntry], {} as IntersectionObserver);
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("a row an agent archived", () => {
  const by = { archived_by: { agent: "claude-code", at: now - 2 * 3_600_000 } };

  it("says who and when, and Restore brings it back in one press", async () => {
    const { f } = show(by);
    expect(await screen.findByText("Archived by Claude Code · 2h")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Restore Checkout" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/a1/status")[0]?.body).toEqual({ status: "active" }));
    expect(await screen.findByText("Restored")).toBeTruthy();
  });

  it("says a failure of the browser in plain words", async () => {
    const log = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    const { services } = show(by);
    const raw = new TypeError("undefined is not an object (evaluating 'e.id')");
    vi.spyOn(services.client, "call").mockRejectedValue(raw);
    fireEvent.click(await screen.findByRole("button", { name: "Restore Checkout" }));
    expect(await screen.findByText("Something went wrong. Try again.")).toBeTruthy();
    expect(log).toHaveBeenCalledWith(expect.any(String), raw);
    log.mockRestore();
  });

  it("counts as seen only once it is on screen", async () => {
    const appear = observer();
    const { f } = show(by);
    await screen.findByText(/^Archived by/);
    vi.useFakeTimers();
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(f.of("POST", "/api/v1/artifacts/archived-seen")).toEqual([]);
    appear();
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(f.of("POST", "/api/v1/artifacts/archived-seen")[0]?.body).toEqual({ rows: [{ id: "a1", at: by.archived_by.at }] });
  });

  it("isn't said of what you archived", async () => {
    show({});
    await act(async () => undefined);
    expect(screen.queryByText(/^Archived by/)).toBeNull();
  });
});

it("marks a drawing with changes on this device", async () => {
  const { words } = await import("../../app/unsentStore.ts");
  words.keep("home", "drawing", "a1", "{}");
  try {
    show({ kind: "drawing", status: "active" });
    expect(screen.getByText(/not saved/i).closest(".wait")).toBeTruthy();
  } finally {
    words.drop("home", "drawing", "a1");
  }
});

it("marks a note whose drawing has changes on this device, and no other note", async () => {
  const { words } = await import("../../app/unsentStore.ts");
  words.keep("home", "drawing", "a12/map.excalidraw", "{}");
  try {
    const note = { kind: "canvas", status: "active" } as const;
    show(note);
    expect(screen.queryByText(/not saved/i)).toBeNull();
    cleanup();
    words.keep("home", "drawing", "a1/map.excalidraw", "{}");
    show(note);
    expect(screen.getByRole("link").getAttribute("aria-label")).toContain("Not saved");
    expect(screen.getByText(/not saved/i)).toBeTruthy();
  } finally {
    for (const key of ["a1/map.excalidraw", "a12/map.excalidraw"]) words.drop("home", "drawing", key);
  }
});

it("does not send web readers to the web for an agent drawing", () => {
  show({ kind: "drawing", status: "active", posts: 2, files: { count: 1, ext: "file", type: "application/octet-stream", size: 10 } });
  const row = screen.getByRole("link");
  expect(row.querySelector(".facts")?.textContent).toMatch(/Drawing.*· v2$/);
  expect(row.textContent).not.toContain("on the web");
  expect(row.getAttribute("aria-label")).not.toContain("on the web");
  expect(row.querySelector(".thumb")?.textContent).not.toBe("FILE");
});
