import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { EMPTY_FILTER, type LibraryFilter } from "@cadenza/app-state";
import { sourceLib } from "../../test/library";
import { SafeArea } from "../../test/safeArea";
import { FilterSheet } from "./FilterSheet";
import { screenReaderProblems } from "../../test/a11y";

const libs = [sourceLib("home", []), sourceLib("work", [], { signedIn: false })];

async function setup(filter: LibraryFilter) {
  const onChange = jest.fn();
  await render(<FilterSheet visible filter={filter} libs={libs} onChange={onChange} onClose={() => undefined} />, {
    wrapper: SafeArea,
  });
  return onChange;
}

describe("FilterSheet", () => {
  it("shows Who, Where and Also with the current choices checked", async () => {
    await setup({ ...EMPTY_FILTER, who: "yours", also: ["public"] });
    for (const h of ["Filter", "Who", "Where", "Also"]) expect(screen.getByRole("header", { name: h })).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Yours" }).props.accessibilityState.checked).toBe(true);
    expect(screen.getAllByRole("radio", { name: "All" }).map((r) => r.props.accessibilityState.checked)).toEqual([false, true]);
    expect(screen.getByRole("switch", { name: "Public, Has a public copy" }).props.accessibilityState.checked).toBe(true);
    expect(screen.getByRole("switch", { name: /^Approved/ }).props.accessibilityState.checked).toBe(false);
    expect(screenReaderProblems()).toEqual([]);
  });
  it("lists each source and its machines; a signed-out source can't be picked", async () => {
    const onChange = await setup(EMPTY_FILTER);
    expect(screen.getByRole("radio", { name: "home" })).toBeTruthy();
    expect(screen.getByRole("radio", { name: "vm0" })).toBeTruthy();
    const work = screen.getByRole("radio", { name: "work, Signed out" });
    expect(work.props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(work);
    expect(onChange).not.toHaveBeenCalled();
  });
  it("picks Who, Where and Also", async () => {
    const onChange = await setup(EMPTY_FILTER);
    await fireEvent.press(screen.getByRole("radio", { name: "From agents" }));
    expect(onChange).toHaveBeenLastCalledWith({ ...EMPTY_FILTER, who: "agents" });
    await fireEvent.press(screen.getByRole("radio", { name: "vm0" }));
    expect(onChange).toHaveBeenLastCalledWith({ ...EMPTY_FILTER, where: { source: "home", machine: "m1" } });
    await fireEvent.press(screen.getByRole("switch", { name: /^Approved/ }));
    expect(onChange).toHaveBeenLastCalledWith({ ...EMPTY_FILTER, also: ["approved"] });
  });
  it("Clear keeps the search", async () => {
    const onChange = await setup({ ...EMPTY_FILTER, q: "check", need: true, who: "shared" });
    await fireEvent.press(screen.getByRole("button", { name: "Clear" }));
    expect(onChange).toHaveBeenCalledWith({ ...EMPTY_FILTER, q: "check" });
  });
});
