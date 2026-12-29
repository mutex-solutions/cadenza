import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { fakeClient, fakeShell, inApp, renderInApp } from "../../test/artifact";
import { AppContext } from "../../context";
import { PairSheet } from "./PairSheet";

function twoSources() {
  const home = fakeClient({ "pair-approve": () => ({ name: "vm0" }) });
  const local = fakeClient({ "pair-approve": () => ({ name: "laptop" }) });
  const shell = fakeShell({
    sources: {
      list: [
        { id: "src1", name: "Mutex", url: "https://cadenza.mutex.solutions" },
        { id: "lan", name: "192.168.100.102", url: "http://192.168.100.102:18495" },
      ],
      conns: {
        src1: { source: { id: "src1" }, signedIn: true, client: home },
        lan: { source: { id: "lan" }, signedIn: true, client: local },
      },
    } as never,
  });
  return { home, local, shell };
}

describe("PairSheet", () => {
  it("with two sources, sends the code to the one picked (QA F13)", async () => {
    const { home, local, shell } = twoSources();
    await renderInApp(<PairSheet visible chooseSource onClose={jest.fn()} />, { shell, client: home });
    expect(screen.getByRole("radio", { name: "Mutex" })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: "192.168.100.102" }));
    await fireEvent.changeText(screen.getByTestId("pair-code"), "AVY-ZDF");
    await fireEvent.press(screen.getByTestId("pair-approve"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("laptop is paired"));
    expect(local.call).toHaveBeenCalledWith("pair-approve", { body: { code: "AVY-ZDF", name: "" } });
    expect(home.call).not.toHaveBeenCalledWith("pair-approve", expect.anything());
  });

  it("is a sheet of the settings, with an example that is anybody's computer", async () => {
    const { home, shell } = twoSources();
    const onClose = jest.fn();
    await renderInApp(<PairSheet visible onClose={onClose} />, { shell, client: home });
    expect(screen.getByPlaceholderText("laptop")).toBeTruthy();
    expect(screen.queryByTestId("sheet-close")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Cancel" }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("says which command each Copy copies", async () => {
    const { home, shell } = twoSources();
    await renderInApp(<PairSheet visible onClose={jest.fn()} />, { shell, client: home });
    expect(screen.getByRole("button", { name: "Copy the install command" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Copy the login command" })).toBeTruthy();
  });

  it("keeps Approve out of the part that scrolls, so the keyboard can't push it out of sight", async () => {
    const { home, shell } = twoSources();
    await renderInApp(<PairSheet visible onClose={jest.fn()} />, { shell, client: home });
    const scrolls = screen.getByTestId("pair-sheet-scroll");
    expect(within(scrolls).getByTestId("pair-code")).toBeTruthy();
    expect(within(scrolls).queryByTestId("pair-approve")).toBeNull();
    expect(screen.getByTestId("pair-approve")).toBeTruthy();
  });

  it("shows the login command with the picked source's address", async () => {
    const { home, shell } = twoSources();
    await renderInApp(<PairSheet visible chooseSource onClose={jest.fn()} />, { shell, client: home });
    expect(screen.getByTestId("pair-login")).toHaveTextContent("cadenza login cadenza.mutex.solutions");
    await fireEvent.press(screen.getByRole("radio", { name: "192.168.100.102" }));
    expect(screen.getByTestId("pair-login")).toHaveTextContent("cadenza login http://192.168.100.102:18495");
    expect(screen.getByText(/install\.sh \| sh/)).toBeTruthy();
  });

  it("tells two servers on one computer apart by their address", async () => {
    const a = fakeClient({});
    const shell = fakeShell({
      sources: {
        list: [
          { id: "192.168.1.5:8080", name: "Cadenza", url: "http://192.168.1.5:8080" },
          { id: "192.168.1.5:9090", name: "Cadenza", url: "http://192.168.1.5:9090" },
        ],
        conns: {
          "192.168.1.5:8080": { source: { id: "192.168.1.5:8080" }, signedIn: true, client: a },
          "192.168.1.5:9090": { source: { id: "192.168.1.5:9090" }, signedIn: true, client: fakeClient({}) },
        },
      } as never,
    });
    await renderInApp(<PairSheet visible chooseSource onClose={jest.fn()} />, { shell, client: a });
    expect(screen.getByRole("radio", { name: "Cadenza, 192.168.1.5:8080" })).toBeTruthy();
    expect(screen.getByRole("radio", { name: "Cadenza, 192.168.1.5:9090" })).toBeTruthy();
  });

  it("from one source's Settings, pairs with that source and asks nothing", async () => {
    const { home, shell } = twoSources();
    await renderInApp(<PairSheet visible onClose={jest.fn()} />, { shell, client: home });
    expect(screen.queryByRole("radio")).toBeNull();
  });

  it("pairs with no other source when the one picked goes, and keeps the code", async () => {
    const { home, local, shell } = twoSources();
    const view = await renderInApp(<PairSheet visible chooseSource onClose={jest.fn()} />, { shell, client: home });
    await fireEvent.press(screen.getByRole("radio", { name: "192.168.100.102" }));
    await fireEvent.changeText(screen.getByTestId("pair-code"), "AVY-ZDF");
    const { list, conns } = shell.sources;
    const left = { ...shell, sources: { ...shell.sources, list: list!.slice(0, 1), conns: { src1: conns.src1! } } };
    await view.rerender(inApp(<PairSheet visible chooseSource onClose={jest.fn()} />, { shell: left, client: home }));
    expect(screen.getByRole("radio", { name: "Mutex" })).not.toBeChecked();
    expect(screen.getByText("Choose a server.")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("pair-approve"));
    expect(home.call).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByRole("radio", { name: "Mutex" }));
    await fireEvent.press(screen.getByTestId("pair-approve"));
    await waitFor(() => expect(home.call).toHaveBeenCalledWith("pair-approve", { body: { code: "AVY-ZDF", name: "" } }));
    expect(local.call).not.toHaveBeenCalled();
  });

  it("keeps the source picked and the code when the first source goes", async () => {
    const { home, local, shell } = twoSources();
    const { list, conns } = shell.sources;
    const third = { id: "lab", name: "Lab", url: "http://lab.test", addedAt: 2 };
    const at = (ids: string[]) => ({
      ...shell,
      sources: {
        ...shell.sources,
        list: [...list!, third].filter((s) => ids.includes(s.id)),
        conns: { ...conns, lab: { source: third, signedIn: true, client: fakeClient({}) } } as never,
      },
    });
    const draw = (ids: string[], sourceId: string, client: typeof home) => {
      const shellNow = at(ids);
      return inApp(
        <AppContext.Consumer>
          {(app) => (
            <AppContext.Provider value={{ ...app!, sourceId }}>
              <PairSheet visible chooseSource onClose={jest.fn()} />
            </AppContext.Provider>
          )}
        </AppContext.Consumer>,
        { shell: shellNow, client },
      );
    };
    const view = await render(draw(["src1", "lab", "lan"], "src1", home));
    await fireEvent.press(screen.getByRole("radio", { name: "192.168.100.102" }));
    await fireEvent.changeText(screen.getByTestId("pair-code"), "AVY-ZDF");
    await view.rerender(draw(["lab", "lan"], "lab", home));
    expect(screen.getByRole("radio", { name: "192.168.100.102" })).toBeChecked();
    await fireEvent.press(screen.getByTestId("pair-approve"));
    await waitFor(() => expect(local.call).toHaveBeenCalledWith("pair-approve", { body: { code: "AVY-ZDF", name: "" } }));
  });
});
