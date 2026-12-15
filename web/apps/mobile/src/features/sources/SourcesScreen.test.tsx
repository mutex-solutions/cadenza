import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { HOSTED_URL } from "@cadenza/app-state";
import { aSource, shellOf } from "../../test/shellSources";
import { SourcesScreen } from "./SourcesScreen";

const HOME = aSource("http://cz.local:8080", "Home");
const HOSTED = aSource(HOSTED_URL, "Cadenza");

describe("SourcesScreen", () => {
  it("shows each source signed in or out, and signs in to a signed-out one", async () => {
    const onAdd = jest.fn();
    const { Wrapper } = shellOf([HOME, HOSTED], { signedIn: [HOSTED.id] });
    await render(<SourcesScreen onAdd={onAdd} />, { wrapper: Wrapper });
    expect(screen.getByText("cz.local:8080 · Signed out")).toBeTruthy();
    expect(screen.getByText("cadenza.mutex.solutions · Signed in")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Sign in" }));
    expect(onAdd).toHaveBeenCalledWith(HOME.url);
  });

  it("adds a source, and offers the hosted one only when it isn't there", async () => {
    const onAdd = jest.fn();
    const { Wrapper } = shellOf([HOME]);
    await render(<SourcesScreen onAdd={onAdd} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Add a source" }));
    expect(onAdd).toHaveBeenLastCalledWith();
    await fireEvent.press(screen.getByRole("button", { name: "cadenza.mutex.solutions" }));
    expect(onAdd).toHaveBeenLastCalledWith(HOSTED_URL);

    const two = shellOf([HOME, HOSTED]);
    await render(<SourcesScreen onAdd={onAdd} />, { wrapper: two.Wrapper });
    expect(screen.queryByRole("button", { name: "cadenza.mutex.solutions" })).toBeNull();
  });

  it("signs out and removes, saying so", async () => {
    const { shell, sources, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Sign out" }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Signed out"));
    expect(sources.signOut).toHaveBeenCalledWith(HOME.id);
    sources.remove.mockRejectedValueOnce(new Error("Storage is locked"));
    await fireEvent.press(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Storage is locked"));
  });

  it("renames a source when the name changes, not when it doesn't", async () => {
    const { sources, Wrapper } = shellOf([HOME]);
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    const field = screen.getByLabelText("Name of cz.local:8080");
    await fireEvent(field, "endEditing");
    expect(sources.rename).not.toHaveBeenCalled();
    await fireEvent.changeText(field, "Homelab");
    await fireEvent(field, "endEditing");
    expect(sources.rename).toHaveBeenCalledWith(HOME.id, "Homelab");
  });

  it("goes back", async () => {
    const { shell, Wrapper } = shellOf([]);
    await render(<SourcesScreen onAdd={() => undefined} />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: "Back" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
  });
});
