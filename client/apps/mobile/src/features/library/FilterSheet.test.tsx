import { describe, expect, it, jest } from "@jest/globals";
import { AccessibilityInfo, StyleSheet } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { EMPTY_FILTER, type LibraryFilter, type SourceLibrary } from "@cadenza/app-state";
import { sourceLib } from "../../test/library";
import { SafeArea } from "../../test/safeArea";
import { FilterSheet } from "./FilterSheet";
import { screenReaderProblems } from "../../test/a11y";

const signed = [sourceLib("home", []), sourceLib("work", [], { signedIn: false })];

const counts = (agents?: string[]) =>
  ({ total: 1, matching: 1, needs_you: 0, starred: 0, clients: [], authors: [], agents }) as unknown as SourceLibrary["counts"];
const servers = (...all: (string[] | undefined)[]) => all.map((a, n) => sourceLib(`s${n}`, [], { counts: counts(a) }));
const names = (role: "radio" | "switch") => screen.getAllByRole(role).map((r) => String(r.props.accessibilityLabel));

async function setup(filter: LibraryFilter, libs: SourceLibrary[] = signed) {
  const onChange = jest.fn();
  await render(<FilterSheet visible filter={filter} libs={libs} onChange={onChange} onClose={() => undefined} />, {
    wrapper: SafeArea,
  });
  return onChange;
}

describe("FilterSheet", () => {
  it("shows Who, Where and Also with the current choices checked", async () => {
    await setup({ ...EMPTY_FILTER, who: "yours", also: ["public"] });
    for (const h of ["Filter", "Who", "Access", "Where", "Also"]) expect(screen.getByRole("header", { name: h })).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Yours" }).props.accessibilityState.checked).toBe(true);
    expect(screen.getAllByRole("radio", { name: "All" }).map((r) => r.props.accessibilityState.checked)).toEqual([false, true]);
    expect(screen.getByRole("switch", { name: "Public, Has a public page" }).props.accessibilityState.checked).toBe(true);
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
  it("names the agents of every server under From agents, lower and further in", async () => {
    const onChange = await setup({ ...EMPTY_FILTER, who: "agents" }, servers(["codex"], undefined, ["opencode", "codex"]));
    expect(names("radio").slice(0, 6)).toEqual(["All", "Yours", "Shared with you", "From agents", "Codex, agent", "OpenCode, agent"]);
    const codex = screen.getByRole("radio", { name: "Codex, agent" });
    expect(StyleSheet.flatten(codex.props.style)).toMatchObject({ minHeight: 48, paddingLeft: 32 });
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(codex);
    expect(onChange).toHaveBeenLastCalledWith({ ...EMPTY_FILTER, agent: "codex" });
  });
  it("checks the chosen agent and no other choice under Who", async () => {
    await setup({ ...EMPTY_FILTER, agent: "codex" }, servers(["codex", "gemini"]));
    const checked = screen.getAllByRole("radio").filter((r) => r.props.accessibilityState.checked);
    expect(checked.map((r) => r.props.accessibilityLabel)).toEqual(["Codex, agent", "All"]);
  });
  it("offers no names with one agent, and neither filter where no server knows them", async () => {
    await setup(EMPTY_FILTER, servers(["codex"]));
    expect(screen.queryByRole("radio", { name: /, agent$/ })).toBeNull();
    expect(names("switch")[0]).toBe("Only you, No one else can open it or see its title");
    await screen.unmount();
    await setup(EMPTY_FILTER, servers(undefined));
    expect(screen.queryByRole("switch", { name: /^Only you/ })).toBeNull();
  });
  it("lets Only you win over what others can open, and says so", async () => {
    const say = jest.spyOn(AccessibilityInfo, "announceForAccessibility").mockImplementation(() => undefined);
    const onChange = await setup({ ...EMPTY_FILTER, agent: "codex", also: ["public", "readable"] }, servers(["codex", "gemini"]));
    await fireEvent.press(screen.getByRole("switch", { name: /^Only you/ }));
    expect(onChange).toHaveBeenLastCalledWith({ ...EMPTY_FILTER, agent: "codex", also: ["only_you"] });
    expect(say.mock.calls).toEqual([["Agents can read and Public are off."]]);
    say.mockRestore();
  });
  it("Clear keeps the search, Needs you and Starred, which have their own buttons", async () => {
    const onChange = await setup({ ...EMPTY_FILTER, q: "check", need: true, star: true, who: "shared", also: ["public"] });
    await fireEvent.press(screen.getByRole("button", { name: "Clear" }));
    expect(onChange).toHaveBeenCalledWith({ ...EMPTY_FILTER, q: "check", need: true, star: true });
  });
});
