import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { AppState, Linking, StyleSheet, type ViewStyle } from "react-native";
import { sharpChoice } from "@cadenza/app-state";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { colorsFor } from "../../lib/palette";
import { screenReaderProblems } from "../../test/a11y";
import { LOCAL, PUBLIC, showPage } from "../../test/settingsPage";
import { ServerPage } from "./ServerPage";
import { SettingsErrors } from "./settingsErrors";

const show = (answers: Record<string, unknown> = {}, serverUrl = "http://cz.local") =>
  showPage(
    <SettingsErrors>
      <ServerPage />
    </SettingsErrors>,
    { version: PUBLIC, me: { role: "member" }, retention: { archived_days: 0 }, ...answers },
    { serverUrl },
  );
const pick = (value: string) => fireEvent.press(screen.getByTestId(`pick-${value}`));
const toFront = async (listen: jest.Mocked<typeof AppState.addEventListener>) =>
  act(async () => listen.mock.calls.forEach(([, back]) => back("active")));

afterEach(() => void jest.restoreAllMocks());

describe("Server", () => {
  it("says where and what the server is, and what it stores", async () => {
    await show({
      usage: { artifacts: 4, max_artifacts: 5, bytes: 1_288_490_189, max_bytes: 10 * 1024 ** 3 },
      retention: { archived_days: 0 },
      pictures: { keep_sharp: false },
    });
    expect(await screen.findByLabelText("Version, 0.3.16")).toBeTruthy();
    expect(screen.getByLabelText("Address, cz.local")).toBeTruthy();
    expect(screen.getByTestId("storage").props.accessibilityLabel).toMatch(/^Storage, 1\.2\sGB of 10\sGB$/);
    expect(screen.getByText(/Their files count for 7 more days\./)).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Pictures, Smaller" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Keep archived items, Forever" })).toBeTruthy();
    expect(screen.queryByTestId("server-admin")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("warns in red which limit is nearly used up, also one that has no row before", async () => {
    const at = (artifacts: number, gb: number) => ({ artifacts, max_artifacts: 500, bytes: gb * 1024 ** 3, max_bytes: 10 * 1024 ** 3 });
    const red = { color: colorsFor("light", null).colors.danger };
    let usage = at(100, 7);
    await show({ usage: () => usage });
    expect(await screen.findByText(/^7.*of 10/)).not.toHaveStyle(red);
    expect(screen.queryByTestId("artifacts")).toBeNull();
    await screen.unmount();
    usage = at(480, 9);
    await show({ usage: () => usage });
    expect(await screen.findByText(/^9.*of 10/)).toHaveStyle(red);
    expect(screen.getByText("480 of 500")).toHaveStyle(red);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("reads what is stored again when the phone returns to the app", async () => {
    const listen = jest.mocked(AppState.addEventListener).mockClear();
    let bytes = 1024 ** 3;
    await show({ usage: () => ({ artifacts: 1, max_artifacts: 5, bytes, max_bytes: 0 }) });
    expect((await screen.findByTestId("storage")).props.accessibilityLabel).toMatch(/1\sGB/);
    bytes = 2 * 1024 ** 3;
    await toFront(listen);
    expect(screen.getByTestId("storage").props.accessibilityLabel).toMatch(/2\sGB/);
  });

  it.each(["owner", "admin"])("leads an %s to the server's admin in the browser", async (role) => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await show({ me: { role } });
    await fireEvent.press(await screen.findByRole("button", { name: "Server admin" }));
    expect(open).toHaveBeenCalledWith("http://cz.local/admin");
  });

  it("has no admin on a Local server", async () => {
    await show({ version: LOCAL, me: { role: "owner" } });
    await screen.findByTestId("server-version");
    expect(screen.queryByTestId("server-admin")).toBeNull();
  });

  it("opens the export page at the web app's origin", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await show({}, "https://work.example:8443/library?view=all");
    expect(screen.getByLabelText("Address, work.example:8443")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Export" }));
    expect(open).toHaveBeenCalledWith("https://work.example:8443/settings/data");
  });

  it("keeps the ways out when the server doesn't answer", async () => {
    await show({ version: new Error("offline"), me: new Error("offline"), usage: new Error("offline") });
    expect(screen.getByLabelText("Address, cz.local")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Export" })).toBeTruthy();
    expect(screen.queryByTestId("server-version")).toBeNull();
    expect(screen.queryByTestId("storage")).toBeNull();
  });
});

describe("Keep archived items", () => {
  it("saves a new number of days", async () => {
    const { call } = await show({ retention: { archived_days: 90 }, "retention-set": { archived_days: 30 } });
    await fireEvent.press(await screen.findByRole("button", { name: /^Keep archived items, 90\sdays$/ }));
    await pick("30");
    expect(call).toHaveBeenCalledWith("retention-set", { body: { archived_days: 30 } });
    expect(screen.getByTestId("pick-30")).toBeChecked();
    await fireEvent.press(screen.getByTestId("sheet-done"));
    expect(screen.getByRole("button", { name: /^Keep archived items, 30\sdays$/ })).toBeTruthy();
  });

  it("goes back to the days before when saving fails", async () => {
    const { call } = await show({ retention: { archived_days: 90 }, "retention-set": new PlainError("retention not saved") });
    await fireEvent.press(await screen.findByTestId("row-keep"));
    await pick("0");
    expect(call).toHaveBeenCalledWith("retention-set", { body: { archived_days: 0 } });
    expect(await screen.findByText("Retention not saved.")).toBeTruthy();
    expect(screen.getByTestId("pick-90")).toBeChecked();
  });
});

describe("Pictures", () => {
  it("shows the account's choice and saves another", async () => {
    const { call, shell } = await show({ pictures: { keep_sharp: false }, "pictures-set": { keep_sharp: true } });
    await fireEvent.press(await screen.findByTestId("row-pictures"));
    await pick("sharp");
    expect(call).toHaveBeenCalledWith("pictures-set", { body: { keep_sharp: true } });
    expect(screen.getByRole("radio", { name: "Sharper" })).toBeChecked();
    expect(shell.toast).toHaveBeenCalledWith("New PNG pictures stay sharp");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("holds for an upload that can't ask, over what the last upload heard", async () => {
    const answers: Record<string, unknown> = { pictures: { keep_sharp: false }, "pictures-set": { keep_sharp: true } };
    const { client } = await show({ pictures: () => answers.pictures, "pictures-set": () => answers["pictures-set"] });
    expect(await sharpChoice(client)()).toBe(false);
    await fireEvent.press(await screen.findByTestId("row-pictures"));
    await pick("sharp");
    answers.pictures = Promise.reject(new PlainError("offline"));
    expect(await sharpChoice(client)()).toBe(true);
  });

  it("takes one choice at a time, so it shows what the server kept last", async () => {
    let release = () => {};
    const first = new Promise<void>((done) => (release = done));
    let kept = false;
    await show({
      pictures: { keep_sharp: false },
      "pictures-set": (o: { body: { keep_sharp: boolean } }) => {
        kept = o.body.keep_sharp;
        return kept ? first.then(() => ({ keep_sharp: true })) : { keep_sharp: false };
      },
    });
    await fireEvent.press(await screen.findByTestId("row-pictures"));
    await pick("sharp");
    await pick("small");
    await act(async () => release());
    expect(kept).toBe(true);
    expect(screen.getByTestId("pick-sharp")).toBeChecked();
    await pick("small");
    expect(screen.getByTestId("pick-small")).toBeChecked();
    expect(kept).toBe(false);
  });

  it("shows a choice made elsewhere when the app is back in front", async () => {
    const listen = jest.mocked(AppState.addEventListener).mockClear();
    let keep_sharp = false;
    await show({ pictures: () => ({ keep_sharp }) });
    await screen.findByRole("button", { name: "Pictures, Smaller" });
    keep_sharp = true;
    await toFront(listen);
    expect(screen.getByRole("button", { name: "Pictures, Sharper" })).toBeTruthy();
  });

  it("goes back to the old choice when saving fails", async () => {
    await show({ pictures: { keep_sharp: true }, "pictures-set": new PlainError("not saved") });
    await fireEvent.press(await screen.findByTestId("row-pictures"));
    await pick("small");
    expect(await screen.findByText("Not saved.")).toBeTruthy();
    expect(screen.getByTestId("pick-sharp")).toBeChecked();
  });

  it("isn't there on a server from before the choice, and says so when it can't be read", async () => {
    const { call, view } = await show({ pictures: new ApiError("not_found", "no such API call", 404) });
    await waitFor(() => expect(call).toHaveBeenCalledWith("pictures"));
    expect(screen.queryByTestId("row-pictures")).toBeNull();
    expect(screen.queryByText(/no such API call/i)).toBeNull();
    await view.unmount();
    await show({ pictures: new PlainError("the server is busy") });
    expect(await screen.findByText("The server is busy.")).toBeTruthy();
  });
});

describe("Password sign-in at home", () => {
  const owner = { version: LOCAL, me: { role: "owner" } };
  const home = { owner_password: true, owner_password_only: true, password: false, passkey: true };
  const row = (checked?: boolean) => screen.findByRole("switch", { name: /^Password sign-in at home/, checked });

  it("is locked while the server's environment sets it", async () => {
    await show({ ...owner, "signin-settings": { ...home, home_password: true, home_password_locked: true } });
    expect(await row(true)).toBeDisabled();
  });

  it.each([
    ["Set on the server itself", { home_password: true, home_password_locked: true }],
    ["Needs a private address", { home_password: false, home_password_blocked: true }],
    ["A password alone can't sign in", { home_password: false, owner_password_only: false }],
  ])("says why it can't be switched: %s", async (why, settings) => {
    await show({ ...owner, "signin-settings": { ...home, ...settings } });
    expect(await screen.findByRole("switch", { name: `Password sign-in at home. ${why}` })).toBeDisabled();
    // The reason is not dimmed with the switch.
    const line = screen.getByText(why);
    expect(line).toHaveStyle({ color: colorsFor("light", null).colors.muted });
    for (let at: typeof line | null = line; at; at = at.parent)
      expect(StyleSheet.flatten(at.props.style as ViewStyle | undefined)?.opacity ?? 1).toBe(1);
  });

  it("warns about network access in the confirmation to turn on", async () => {
    await show({ ...owner, "signin-settings": { ...home, home_password: false } });
    await fireEvent.press(await row(false));
    expect(screen.getByRole("header", { name: "Home sign-in" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Cancel" })).toBeTruthy();
    expect(screen.queryByTestId("sheet-close")).toBeNull();
    expect(screen.getByText(/internet.*tunnel or proxy.*Without HTTPS/)).toHaveStyle({ fontWeight: "700" });
  });

  it("asks for the owner's password to turn off", async () => {
    let saved: unknown;
    const { shell } = await show({
      ...owner,
      "signin-settings": () => ({ ...home, home_password: !saved }),
      "signin-settings-change": (o: unknown) => void (saved = o),
    });
    await fireEvent.press(await row(true));
    expect(saved).toBeUndefined();
    expect(screen.queryByText(/Without HTTPS/)).toBeNull();
    await fireEvent.changeText(screen.getByLabelText("Current password"), "test");
    await fireEvent.press(screen.getByRole("button", { name: "Turn off" }));
    expect(saved).toEqual({ body: { home_password: false, current_password: "test" } });
    expect(await row(false)).toBeTruthy();
    expect(shell.toast).toHaveBeenCalledWith("Home network setting saved");
  });

  it("lets the owner turn a saved choice off that does nothing since a passkey was added, not on", async () => {
    let on = true;
    await show({
      ...owner,
      "signin-settings": () => ({ ...home, owner_password_only: false, home_password: on }),
      "signin-settings-change": () => void (on = false),
    });
    await fireEvent.press(await row(true));
    await fireEvent.changeText(screen.getByLabelText("Current password"), "test");
    await fireEvent.press(screen.getByRole("button", { name: "Turn off" }));
    expect(await row(false)).toBeDisabled();
  });

  it("follows a change made elsewhere when the phone returns to the app", async () => {
    const listen = jest.mocked(AppState.addEventListener).mockClear();
    let on = false;
    await show({ ...owner, "signin-settings": () => ({ ...home, home_password: on }) });
    await row(false);
    on = true;
    await toFront(listen);
    expect(await row(true)).toBeTruthy();
  });

  it("isn't there for anybody else", async () => {
    const { call } = await show({ me: { role: "admin" }, "signin-settings": { ...home, home_password: true } });
    await screen.findByTestId("server-version");
    expect(screen.queryByRole("switch")).toBeNull();
    expect(call).not.toHaveBeenCalledWith("signin-settings");
  });
});
