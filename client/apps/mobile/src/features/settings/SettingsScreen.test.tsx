import { describe, expect, it, jest } from "@jest/globals";
import * as Clipboard from "expo-clipboard";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Linking, ScrollView } from "react-native";
import { PRIVACY_URL } from "../../lib/privacy";
import { aSource, shellOf } from "../../test/shellSources";
import { screenReaderOn } from "../../test/reader";
import { SettingsScreen } from "./SettingsScreen";
import { SourceSettingsScreen } from "./SourceSettingsScreen";
import { screenReaderProblems } from "../../test/a11y";

// The per-source sections have their own tests; here they only show which source they're for.
type Stub = typeof import("../../test/sectionStub");
jest.mock("./NotificationsSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  const { useApp } = jest.requireActual<typeof import("../../context")>("../../context");
  return {
    NotificationsSection: (p: { title: string }) => <Text>{`${p.title} for ${useApp().sourceId}`}</Text>,
  };
});
jest.mock("../../native/notifications", () => ({ systemLimit: async () => null }));
jest.mock("./NotificationPrefs", () => ({ NotificationPrefs: () => null }));
jest.mock("./MutedRequestsSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  const { useApp } = jest.requireActual<typeof import("../../context")>("../../context");
  return {
    MutedRequestsSection: (p: { title: string }) => <Text>{`${p.title} for ${useApp().sourceId}`}</Text>,
  };
});
jest.mock("../../native/newPlace", () => ({ useSavedPlace: () => "", savePlace: jest.fn() }));
jest.mock("./DevicesSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { DevicesSection: () => <Text>Approved phones and browsers</Text> };
});
jest.mock("./SignedInDevices", () => ({ SignedInDevices: () => null }));

jest.mock("./ServerSection", () => ({ ServerSection: () => null }));
jest.mock("./AccountEmailSection", () => ({ AccountEmailSection: () => null }));
jest.mock("./MachinesSection", () => ({ MachinesSection: () => null }));
jest.mock("./AccessSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("AccessSection"));
jest.mock("./DataSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("DataSection"));
jest.mock("./PicturesSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("PicturesSection"));
jest.mock("./SignInSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("SignInSection"));
jest.mock("./PeopleSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("PeopleSection"));
jest.mock("./PublicCopiesSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("PublicCopiesSection"));

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
jest.mock("expo-application", () => ({ nativeApplicationVersion: "0.3.1", nativeBuildVersion: "1000032" }));

const HOME = aSource("http://cz.local", "Home");
const WORK = aSource("https://cadenza.work.example", "Work");

describe("SettingsScreen", () => {
  it("wraps Show the welcome again under Sources instead of running off the edge with large text", async () => {
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByTestId("show-welcome").parent).toHaveStyle({ flexDirection: "row", flexWrap: "wrap" });
  });
  it("says Style, Colours and Font once: the heading, not the choices under it as well", async () => {
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    for (const name of ["Style", "Colours", "Font"]) {
      expect(screen.getByRole("header", { name })).toBeTruthy();
      expect(screen.queryAllByLabelText(name)).toEqual([]);
    }
  });
  it("moves a screen reader to its title when it opens, and to a source's name on its page", async () => {
    const reader = screenReaderOn();
    const { Wrapper } = shellOf([HOME, WORK], { signedIn: [WORK.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(await reader.focused()).toEqual(["Settings"]);
    await screen.unmount();
    await render(<SourceSettingsScreen sourceId={WORK.id} />, { wrapper: Wrapper });
    expect(await reader.focused()).toEqual(["Settings", "Work"]);
    reader.off();
  });

  it("opens the privacy policy from About", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    const { Wrapper } = shellOf([HOME]);
    await render(<SettingsScreen />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByTestId("privacy-policy"));
    expect(open).toHaveBeenCalledWith(PRIVACY_URL);
    open.mockRestore();
  });

  it("copies the version, the commit and the update for a bug report", async () => {
    const { shell, Wrapper } = shellOf([HOME]);
    await render(<SettingsScreen />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: /^Copy version/ }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith(
      expect.stringMatching(/^Cadenza .*0\.3\.1 \(1000032\)\n(Commit \w+\n)?Update none, as installed$/),
    );
    expect(shell.toast).toHaveBeenCalledWith("Copied");
  });

  it("opens the open-source licences from About", async () => {
    const { shell, Wrapper } = shellOf([HOME]);
    await render(<SettingsScreen />, { wrapper: Wrapper });
    await fireEvent.press(screen.getByRole("button", { name: /^Open-source licences/ }));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "licences" } });
  });

  it("keeps the place for Back when a row leads on, and spells Licence one way", async () => {
    const { shell, Wrapper } = shellOf([HOME]);
    await render(<SettingsScreen at={420} />, { wrapper: Wrapper });
    const list = screen.getByTestId("settings");
    expect(list.props.contentOffset).toEqual({ x: 0, y: 420 });
    expect(screen.getByText("Licence")).toBeTruthy();
    await fireEvent.scroll(list, { nativeEvent: { contentOffset: { x: 0, y: 610 } } });
    await fireEvent.press(screen.getByRole("button", { name: /^Open-source licences/ }));
    expect(jest.mocked(shell.nav).mock.calls.map(([a]) => a)).toEqual([
      { type: "replace", screen: { name: "settings", at: 610 } },
      { type: "push", screen: { name: "licences" } },
    ]);
  });

  it("picks a Style, and shows Colours only under Terminal", async () => {
    const { shell, Wrapper } = shellOf([HOME]);
    const { rerender } = await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByRole("button", { name: "Terminal" }).props.accessibilityState).toEqual({ selected: true });
    expect(screen.getByRole("header", { name: "Colours" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("scheme-nord"));
    expect(shell.setLook).toHaveBeenCalledWith({ scheme: "nord" });
    await fireEvent.press(screen.getByTestId("font-jetbrains"));
    expect(shell.setLook).toHaveBeenCalledWith({ font: "jetbrains" });
    await fireEvent.press(screen.getByRole("button", { name: "Slate" }));
    expect(shell.setLook).toHaveBeenCalledWith({ style: "slate" });
    expect(shell.toast).toHaveBeenCalledWith("Style: Slate");
    shell.look = { style: "slate", scheme: "cadenza", font: "geist", textSize: "m" };
    await rerender(<SettingsScreen />);
    expect(screen.queryByRole("header", { name: "Colours" })).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says which version and build of the app this is", async () => {
    const { Wrapper } = shellOf([HOME]);
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByTestId("app-version")).toHaveTextContent(/Version.*0\.3\.1 \(1000032\)/);
  });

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

  it("keeps this phone's settings apart, and opens a signed-in source's own page", async () => {
    const OTHER = aSource("https://other.example", "Other");
    const { shell, Wrapper } = shellOf([HOME, OTHER], { signedIn: [HOME.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    expect(screen.getByRole("header", { name: "This phone" })).toBeTruthy();
    expect(screen.getByRole("header", { name: "New notes and uploads" })).toBeTruthy();
    // The source's own notifications are on its page; here is only the row that leads there.
    expect(screen.queryByText(/^Notifications for/)).toBeNull();
    await fireEvent.press(screen.getByTestId(`source-${HOME.id}`));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "source-settings", source: HOME.id } });
    await fireEvent.press(screen.getByTestId(`source-${OTHER.id}`));
    expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "sources" } });
  });

  it("opens a source's notifications in one press, and comes back to the row", async () => {
    const { shell, Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    await render(<SettingsScreen />, { wrapper: Wrapper });
    await fireEvent.press(await screen.findByRole("button", { name: "Notifications, Off" }));
    expect(jest.mocked(shell.nav).mock.calls.map(([a]) => a)).toEqual([
      { type: "replace", screen: { name: "settings", at: 0 } },
      { type: "push", screen: { name: "source-settings", source: HOME.id, at: "notifications" } },
    ]);
  });

  it("stays at the notifications while the sections above load, until the person touches the page", async () => {
    const reader = screenReaderOn();
    const { Wrapper } = shellOf([HOME], { signedIn: [HOME.id] });
    await render(<SourceSettingsScreen sourceId={HOME.id} at="notifications" />, { wrapper: Wrapper });
    // The page's title would pull the reader, and the page, back to the top.
    expect(await reader.focused()).not.toContain("Home");
    const list = screen.getByTestId("source-settings");
    const scrollTo = jest.spyOn(ScrollView.prototype, "scrollTo" as never).mockImplementation((() => undefined) as never);
    const section = screen.getByTestId("source-notifications");
    const movedTo = (y: number) => fireEvent(section, "layout", { nativeEvent: { layout: { x: 0, y, width: 400, height: 300 } } });
    await movedTo(300);
    await movedTo(900);
    expect(scrollTo.mock.calls).toEqual([[{ y: 300, animated: false }], [{ y: 900, animated: false }]]);
    await fireEvent(list, "touchStart");
    await movedTo(1200);
    expect(scrollTo).toHaveBeenCalledTimes(2);
    scrollTo.mockRestore();
    reader.off();
  });

  it("shows a source's own sections on its page, without its name on each", async () => {
    const { Wrapper } = shellOf([HOME, WORK], { signedIn: [HOME.id, WORK.id] });
    await render(<SourceSettingsScreen sourceId={WORK.id} />, { wrapper: Wrapper });
    expect(screen.getByRole("header", { name: "Work" })).toBeTruthy();
    expect(screen.getByText("Notifications for cadenza.work.example")).toBeTruthy();
    expect(screen.getByText("Clients")).toBeTruthy();
    expect(screen.getByText("Approved phones and browsers")).toBeTruthy();
    expect(screen.queryByText(/for cz\.local/)).toBeNull();
  });
});
