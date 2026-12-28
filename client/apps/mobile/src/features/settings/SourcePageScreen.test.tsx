import { describe, expect, it } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { PlainError } from "@cadenza/app-transport";
import type { SourcePage } from "../../lib/nav";
import { aSource, shellOf } from "../../test/shellSources";
import { serverOf } from "../../test/source";
import { SourcePageScreen } from "./SourcePageScreen";

const HOME = aSource("http://cz.local", "Home");
const WORK = aSource("https://work.example", "Work");

async function show(list: (typeof HOME)[], page: SourcePage, answers: Record<string, unknown> = {}) {
  const { client } = serverOf({ version: { mode: "local", server: "0.3.16" }, access: { level: 2 }, me: { role: "owner" }, ...answers });
  const s = shellOf(list, { signedIn: list.map((x) => x.id), client });
  const view = await render(<SourcePageScreen sourceId={HOME.id} page={page} />, { wrapper: s.Wrapper });
  await act(async () => undefined);
  return { ...s, view };
}

describe("a page of a server's settings", () => {
  it.each<[SourcePage, string]>([
    ["account", "Account"],
    ["access", "Agent access"],
    ["devices", "Devices"],
    ["sharing", "Sharing"],
    ["server", "Server"],
  ])("%s is named after its server only while there are several", async (page, title) => {
    await show([HOME], page);
    expect(screen.getByRole("header", { name: title })).toBeTruthy();
    await screen.unmount();
    await show([HOME, WORK], page);
    expect(screen.getByRole("header", { name: `${title} · Home` })).toBeTruthy();
  });

  it("closes when its sign-in ends", async () => {
    const { shell, sources, view } = await show([HOME], "access");
    expect(shell.nav).not.toHaveBeenCalled();
    sources.conns[HOME.id]!.signedIn = false;
    await view.rerender(<SourcePageScreen sourceId={HOME.id} page="access" />);
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
    expect(screen.queryByTestId("access-levels")).toBeNull();
  });

  it("says why when it can't be read", async () => {
    await show([HOME], "devices", { machines: new PlainError("the server is busy"), "trusted-devices": { devices: [] } });
    expect(await screen.findByText("The server is busy.")).toBeTruthy();
  });
});
