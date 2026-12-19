import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { aSource, shellOf } from "../../test/shellSources";
import { SettingsScreen } from "./SettingsScreen";

// The per-source sections have their own tests; here they only show which source they're for.
jest.mock("./NotificationsSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  const { useApp } = jest.requireActual<typeof import("../../context")>("../../context");
  return {
    NotificationsSection: (p: { title: string }) => <Text>{`${p.title} for ${useApp().sourceId}`}</Text>,
  };
});
jest.mock("./NotificationPrefs", () => ({ NotificationPrefs: () => null }));
jest.mock("./MutedRequestsSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  const { useApp } = jest.requireActual<typeof import("../../context")>("../../context");
  return {
    MutedRequestsSection: (p: { title: string }) => <Text>{`${p.title} for ${useApp().sourceId}`}</Text>,
  };
});
jest.mock("./DevicesSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { DevicesSection: (p: { title: string }) => <Text>{p.title}</Text> };
});

jest.mock("./ServerSection", () => ({ ServerSection: () => null }));
jest.mock("./AccountEmailSection", () => ({ AccountEmailSection: () => null }));
jest.mock("./MachinesSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { MachinesSection: (p: { title: string }) => <Text>{p.title}</Text> };
});
jest.mock("./AccessSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { AccessSection: (p: { title: string }) => <Text>{p.title}</Text> };
});
jest.mock("./DataSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { DataSection: (p: { title: string }) => <Text>{p.title}</Text> };
});
jest.mock("./SignInSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { SignInSection: (p: { title: string }) => <Text>{p.title}</Text> };
});

const HOME = aSource("http://cz.local", "Home");
const WORK = aSource("https://cadenza.work.example", "Work");

describe("SettingsScreen", () => {
  it("picks an appearance, and goes back and to sources", async () => {
    const { shell, Wrapper } = shellOf([HOME]);
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByRole("header", { name: "Appearance" })).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Auto" }).props.accessibilityState).toEqual({ selected: true });
    await fireEvent.press(screen.getByRole("tab", { name: "Dark" }));
    expect(shell.setAppearance).toHaveBeenCalledWith("dark");
    await fireEvent.press(screen.getByTestId(`source-${HOME.id}`));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "sources" } });
    await fireEvent.press(screen.getByRole("button", { name: /^Add a source/ }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source" } });
    await fireEvent.press(screen.getByRole("button", { name: "Show the welcome again" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "welcome" } });
    await fireEvent.press(screen.getByRole("button", { name: "Back to Library" }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "pop" });
    expect(screen.getByText(/Apache 2.0/)).toBeTruthy();
  });

  it("shows one source's sections without its name", async () => {
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByText("Notifications for cz.local")).toBeTruthy();
    expect(screen.getByText("Muted requests for cz.local")).toBeTruthy();
    expect(screen.getByText("Your devices")).toBeTruthy();
  });

  it("names each signed-in source when there are several, and skips signed-out ones", async () => {
    const OTHER = aSource("https://other.example", "Other");
    const { Wrapper } = shellOf([HOME, WORK, OTHER], { signedIn: [HOME.id, WORK.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByText("Notifications · Home for cz.local")).toBeTruthy();
    expect(screen.getByText("Notifications · Work for cadenza.work.example")).toBeTruthy();
    expect(screen.getByText("Muted requests · Work for cadenza.work.example")).toBeTruthy();
    expect(screen.getByText("Your devices · Work")).toBeTruthy();
    expect(screen.queryByText(/Notifications · Other/)).toBeNull();
  });
});
