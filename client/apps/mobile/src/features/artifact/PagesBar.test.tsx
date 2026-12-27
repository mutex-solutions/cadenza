import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { TypeContext } from "../../ui/Text";
import { screenReaderProblems } from "../../test/a11y";
import { renderInApp } from "../../test/artifact";
import { PagesBar } from "./PagesBar";

const nav = (over: object = {}) => ({ index: 1, count: 3, contents: false, press: jest.fn(), ...over });

describe("PagesBar", () => {
  it("says which page is on screen, and presses Contents and the arrows", async () => {
    const n = nav();
    await renderInApp(<PagesBar nav={n} />);
    expect(screen.getByLabelText("Page 2 of 3")).toBeTruthy();
    for (const name of ["Contents", "Previous page", "Next page"]) await fireEvent.press(screen.getByRole("button", { name }));
    expect(n.press.mock.calls).toEqual([["contents"], ["previous"], ["next"]]);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("lets the page number wrap before large text pushes the next arrow off screen", async () => {
    await renderInApp(
      <TypeContext.Provider value={{ scale: 2, mono: "Geist Mono", sans: "Geist" }}>
        <PagesBar nav={nav({ index: 11, count: 24 })} />
      </TypeContext.Provider>,
    );
    expect(screen.getByLabelText("Page 12 of 24")).toHaveStyle({ fontSize: 28, flexShrink: 1 });
    expect(screen.getByRole("button", { name: "Next page" })).toHaveStyle({ minWidth: 44, minHeight: 44 });
  });

  it("turns the arrows off at the ends and over Contents", async () => {
    const off = (name: string) => (screen.getByRole("button", { name }).props.accessibilityState as { disabled: boolean }).disabled;
    const { unmount } = await renderInApp(<PagesBar nav={nav({ index: 0 })} />);
    expect([off("Previous page"), off("Next page")]).toEqual([true, false]);
    await unmount();
    await renderInApp(<PagesBar nav={nav({ contents: true })} />);
    expect([off("Previous page"), off("Next page"), off("Contents")]).toEqual([true, true, false]);
    expect(screen.getByRole("button", { name: "Contents" }).props.accessibilityState).toMatchObject({ expanded: true });
  });

  it("keeps Contents, for Find, on a version with one page, and shows nothing without pages", async () => {
    const { unmount } = await renderInApp(<PagesBar nav={nav({ index: 0, count: 1 })} />);
    expect(screen.getAllByRole("button")).toHaveLength(1);
    expect(screen.getByRole("button", { name: "Contents" })).toBeTruthy();
    await unmount();
    await renderInApp(<PagesBar nav={null} />);
    expect(screen.queryByTestId("pages-bar")).toBeNull();
  });
});
