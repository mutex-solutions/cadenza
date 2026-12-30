import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Link, navigate, renameHere, usePath, useVisit } from "./router.tsx";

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

describe("a screen whose address is renamed", () => {
  function Shown() {
    return <p>{`${usePath()} ${useVisit()}`}</p>;
  }
  const shown = () => screen.getByRole("paragraph").textContent;
  const start = () => {
    history.replaceState(null, "", "/new");
    const view = render(<Shown />);
    return { visit: Number(shown()?.split(" ")[1]), draw: () => view.rerender(<Shown />) };
  };

  it("stays the screen it was, also when it is drawn again; a reload opens the new address", () => {
    const { visit, draw } = start();
    act(() => renameHere("/new/d_1"));
    draw();
    expect(shown()).toBe(`/new ${visit}`);
    expect(location.pathname).toBe("/new/d_1");
    act(() => renameHere("/a/t_1/edit"));
    draw();
    expect(shown()).toBe(`/new ${visit}`);
  });

  it("is opened anew when the person goes to the path it had", () => {
    const { visit } = start();
    act(() => renameHere("/new/d_1"));
    act(() => navigate("/new"));
    expect(shown()).toBe(`/new ${visit + 1}`);
  });

  it("gives way to any other screen, and Back opens the new address", () => {
    const { visit } = start();
    act(() => renameHere("/new/d_1"));
    act(() => navigate("/settings"));
    expect(shown()).toBe(`/settings ${visit}`);
    act(() => {
      history.replaceState(null, "", "/new/d_1");
      dispatchEvent(new PopStateEvent("popstate"));
    });
    expect(shown()).toBe(`/new/d_1 ${visit}`);
  });
});

describe("the addresses of keys for agents", () => {
  const loads = () => {
    const assign = vi.spyOn(location, "assign").mockImplementation(() => undefined);
    const replace = vi.spyOn(location, "replace").mockImplementation(() => undefined);
    return () => [assign.mock.calls, replace.mock.calls];
  };

  it("are entered and left by loading the page, and nowhere else is", () => {
    const loaded = loads();
    navigate("/settings");
    navigate("/settings/agent-keysmith");
    expect(loaded()).toEqual([[], []]);
    navigate("/settings/agent-keys/kr_1");
    navigate("/settings/agent-keys", { replace: true });
    expect(loaded()).toEqual([[["/settings/agent-keys/kr_1"]], [["/settings/agent-keys"]]]);
    expect(location.pathname).toBe("/settings/agent-keysmith");
  });

  it("are one page together, which every other address leaves", () => {
    history.replaceState(null, "", "/settings/agent-keys");
    const loaded = loads();
    navigate("/settings/agent-keys/kr_1");
    expect([location.pathname, loaded()]).toEqual(["/settings/agent-keys/kr_1", [[], []]]);
    navigate("/");
    expect([location.pathname, loaded()]).toEqual(["/settings/agent-keys/kr_1", [[["/"]], []]]);
  });
});
