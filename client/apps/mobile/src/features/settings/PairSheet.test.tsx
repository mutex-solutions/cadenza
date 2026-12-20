import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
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

  it("from one source's Settings, pairs with that source and asks nothing", async () => {
    const { home, shell } = twoSources();
    await renderInApp(<PairSheet visible onClose={jest.fn()} />, { shell, client: home });
    expect(screen.queryByRole("radio")).toBeNull();
  });
});
