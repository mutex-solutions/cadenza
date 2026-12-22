import { fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Link, navigate } from "./router.tsx";

beforeEach(() => history.replaceState(null, "", "/"));
afterEach(() => vi.restoreAllMocks());

describe("the app's own back arrow", () => {
  it("uses the browser's Back to the screen you came from, which keeps your place there", () => {
    const back = vi.spyOn(history, "back").mockImplementation(() => undefined);
    navigate("/a/t1");
    render(
      <Link to="/" back>
        Library
      </Link>,
    );
    fireEvent.click(screen.getByRole("link", { name: "Library" }));
    expect(back).toHaveBeenCalledTimes(1);
    expect(location.pathname).toBe("/a/t1");
  });

  it("moves there plainly when you came from somewhere else, or opened the page directly", () => {
    const back = vi.spyOn(history, "back").mockImplementation(() => undefined);
    history.replaceState(null, "", "/a/t1");
    render(
      <Link to="/" back>
        Library
      </Link>,
    );
    fireEvent.click(screen.getByRole("link", { name: "Library" }));
    expect(location.pathname).toBe("/");
    navigate("/settings");
    navigate("/a/t2");
    fireEvent.click(screen.getByRole("link", { name: "Library" }));
    expect(location.pathname).toBe("/");
    expect(back).not.toHaveBeenCalled();
  });

  it("stays a plain link without the back mark", () => {
    const back = vi.spyOn(history, "back").mockImplementation(() => undefined);
    navigate("/a/t1");
    render(<Link to="/">Home</Link>);
    fireEvent.click(screen.getByRole("link", { name: "Home" }));
    expect(back).not.toHaveBeenCalled();
    expect(location.pathname).toBe("/");
  });
});
