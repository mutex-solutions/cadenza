import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { Linking } from "react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { DataSection } from "./DataSection";
import { screenReaderProblems } from "../../test/a11y";

async function show(role?: string, saved: object | Error = { archived_days: 30 }, now = {}) {
  const { client, call } = fakeClient({ retention: { archived_days: 90, ...now }, "retention-set": saved });
  const { Wrapper } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client}>
        <DataSection title="Data" webUrl="https://work.example:8443/library?view=all" role={role} />
      </InSource>
    </Wrapper>,
  );
  await screen.findByRole("tab", { name: "90 days", selected: true });
  return call;
}

describe("DataSection", () => {
  afterEach(() => {
    jest.restoreAllMocks();
  });

  it("selects the current retention and saves a new number of days", async () => {
    const call = await show("member");
    await fireEvent.press(screen.getByRole("tab", { name: "30 days" }));
    expect(call).toHaveBeenCalledWith("retention-set", { body: { archived_days: 30 } });
    expect(screen.getByRole("tab", { selected: true })).toHaveTextContent("30 days");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("restores the previous selection when saving fails", async () => {
    const call = await show("member", new PlainError("retention not saved"));
    await fireEvent.press(screen.getByRole("tab", { name: "Forever" }));
    expect(call).toHaveBeenCalledWith("retention-set", { body: { archived_days: 0 } });
    expect(await screen.findByText("Retention not saved.")).toBeTruthy();
    expect(screen.getByRole("tab", { selected: true })).toHaveTextContent("90 days");
  });

  it("lets agents archive other agents' work", async () => {
    const call = await show("member", { archived_days: 90, agents_archive_others: true }, { agents_archive_others: false });
    const agents = () => screen.getByRole("switch", { name: /^Agents can archive other agents' work/ });
    expect(agents()).not.toBeChecked();
    await fireEvent.press(agents());
    expect(call).toHaveBeenCalledWith("retention-set", { body: { agents_archive_others: true } });
    expect(agents()).toBeChecked();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("has no such switch on a server that can't do it", async () => {
    await show("member");
    expect(screen.queryByRole("switch")).toBeNull();
  });

  it("turns the switch back when saving fails", async () => {
    await show("member", new PlainError("not saved"), { agents_archive_others: false });
    await fireEvent.press(screen.getByRole("switch"));
    expect(await screen.findByText("Not saved.")).toBeTruthy();
    expect(screen.getByRole("switch")).not.toBeChecked();
  });

  // Two saves on their way could arrive in one order and answer in the other.
  it.each([
    ["the switch", () => screen.getByRole("switch"), () => screen.getByRole("switch")],
    ["the days", () => screen.getByRole("tab", { name: "30 days" }), () => screen.getByRole("tab", { name: "Forever" })],
  ])("saves one change of %s at a time", async (_what, first, second) => {
    const saves: ((v: object) => void)[] = [];
    const save = () => new Promise((resolve) => saves.push(resolve));
    const call = await show("member", save as unknown as object, { agents_archive_others: false });
    const saved = () => call.mock.calls.filter(([name]) => name === "retention-set").map(([, opts]) => opts);
    await fireEvent.press(first());
    await fireEvent.press(second());
    expect(saved()).toHaveLength(1);
    await act(async () => saves[0]!({ archived_days: 30, agents_archive_others: true }));
    await fireEvent.press(second());
    expect(saved()).toHaveLength(2);
  });

  it("has no switch on a server that can't do it", async () => {
    await show("member");
    expect(screen.queryByRole("switch")).toBeNull();
  });

  it("opens the export page at the web app's origin, and says what that export leaves out", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await show("member");
    // The export holds no list of people, so the line does not promise one.
    expect(
      screen.getByText(
        "Export this source there: artifacts, files, versions, access you gave and settings in one file. Notes on this phone only aren't included.",
      ),
    ).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: /^Open export in browser/ }));
    expect(open).toHaveBeenCalledWith("https://work.example:8443/settings/data");
  });

  it.each(["member", "admin"])("offers Delete account to a %s", async (role) => {
    await show(role);
    expect(screen.getByRole("button", { name: "Delete account" })).toBeTruthy();
  });

  it.each(["owner", undefined])("hides Delete account when the role is %s", async (role) => {
    await show(role);
    expect(screen.queryByRole("button", { name: "Delete account" })).toBeNull();
  });
});
