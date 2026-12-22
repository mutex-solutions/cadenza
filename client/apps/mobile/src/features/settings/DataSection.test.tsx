import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Linking } from "react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { DataSection } from "./DataSection";
import { screenReaderProblems } from "../../test/a11y";

async function show(role?: string, saved: { archived_days: number } | Error = { archived_days: 30 }) {
  const { client, call } = fakeClient({ retention: { archived_days: 90 }, "retention-set": saved });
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
    const call = await show("member", new Error("retention not saved"));
    await fireEvent.press(screen.getByRole("tab", { name: "Keep forever" }));
    expect(call).toHaveBeenCalledWith("retention-set", { body: { archived_days: 0 } });
    expect(await screen.findByText("Retention not saved.")).toBeTruthy();
    expect(screen.getByRole("tab", { selected: true })).toHaveTextContent("90 days");
  });

  it("opens Export everything at the web app's origin", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await show("member");
    // The export holds no list of people, so the line does not promise one.
    expect(screen.getByText("Artifacts, files, versions, permissions and settings in one file. Opens in your browser.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: /^Export everything/ }));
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
