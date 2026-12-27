import { usageAtWarning } from "@cadenza/app-state/test/library";
import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { AppState, Linking } from "react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { SourceSettings } from "./SourceSettings";
import { screenReaderProblems } from "../../test/a11y";

// The sections have their own tests; here they only say they're shown.
type Stub = typeof import("../../test/sectionStub");
jest.mock("./NotificationsSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { NotificationsSection: (p: { title: string }) => <Text>{p.title}</Text> };
});
jest.mock("./NotificationPrefs", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { NotificationPrefs: () => <Text>Quiet hours</Text> };
});
jest.mock("./MutedRequestsSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { MutedRequestsSection: (p: { title: string }) => <Text>{p.title}</Text> };
});
jest.mock("./DevicesSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { DevicesSection: () => <Text>Approved phones and browsers</Text> };
});
jest.mock("./SignedInDevices", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { SignedInDevices: () => <Text>Signed-in phones and browsers</Text> };
});
jest.mock("./MachinesSection", () => {
  const { Text } = jest.requireActual<typeof import("react-native")>("react-native");
  return { MachinesSection: (p: { source: string }) => <Text>CLIs of {p.source}</Text> };
});
jest.mock("./AccountEmailSection", () => ({ AccountEmailSection: () => null }));

jest.mock("./AccessSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("AccessSection"));
jest.mock("./DataSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("DataSection"));
jest.mock("./PicturesSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("PicturesSection"));
jest.mock("./SignInSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("SignInSection"));
jest.mock("./PeopleSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("PeopleSection"));
jest.mock("./PublicCopiesSection", () => jest.requireActual<Stub>("../../test/sectionStub").sectionStub("PublicCopiesSection"));

const PUBLIC = {
  mode: "public",
  server: "0.2.7",
  signup: "invite",
  push: false,
  share_hosts: true,
  signin_methods: ["passkey"],
  legal: {},
};

async function show(answers: Record<string, unknown>, many = false) {
  const { client } = fakeClient(answers);
  const { Wrapper, shell } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client}>
        <SourceSettings name="Work" many={many} hasClient />
      </InSource>
    </Wrapper>,
  );
  return shell;
}

describe("SourceSettings", () => {
  it("gives an owner of a Public server one Server admin row that opens /admin in the browser", async () => {
    const open = jest.spyOn(Linking, "openURL").mockResolvedValue(undefined);
    await show({ version: PUBLIC, me: { role: "owner" } });
    const row = await screen.findByTestId("server-admin");
    expect(screen.getByText("0.2.7")).toBeTruthy();
    expect(screen.getByText("cz.local")).toBeTruthy();
    await fireEvent.press(row);
    expect(open).toHaveBeenCalledWith("http://cz.local/admin");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("keeps Notifications, with the choices the server stores, when the server can't send to phones", async () => {
    await show({ version: { ...PUBLIC, push: { web: true, apps: false } }, me: { role: "member" } });
    await screen.findByText("0.2.7");
    expect(screen.getByText("Notifications")).toBeTruthy();
    expect(screen.getByText("Quiet hours")).toBeTruthy();
  });

  it("leaves out what the server can't do: no Local devices on a Public server", async () => {
    await show({ version: PUBLIC, me: { role: "member" } });
    await screen.findByText("0.2.7");
    expect(screen.queryByText("Approved phones and browsers")).toBeNull();
    expect(screen.getByText("Clients")).toBeTruthy();
    expect(screen.getByText("Signed-in phones and browsers")).toBeTruthy();
    expect(screen.getByText("CLIs of Work")).toBeTruthy();
    expect(screen.getByText("Sharing")).toBeTruthy();
    expect(screen.getByText("Pictures")).toBeTruthy();
    expect(screen.queryByTestId("server-admin")).toBeNull();
    expect(screen.getByText("Muted requests")).toBeTruthy();
  });

  it("shows admins the row too, never members, and names the source when there are several", async () => {
    await show({ version: PUBLIC, me: { role: "admin" } }, true);
    expect(await screen.findByTestId("server-admin")).toBeTruthy();
    expect(screen.getByText("Server · Work")).toBeTruthy();
  });

  it("keeps the usual sections on a Local server, without an admin row", async () => {
    await show({ version: { mode: "local", server: "0.2.6", legal: {} }, me: { role: "owner" } });
    await screen.findByText("0.2.6");
    expect(screen.getByText("Notifications")).toBeTruthy();
    expect(screen.getByText("Approved phones and browsers")).toBeTruthy();
    expect(screen.queryByText("Password on the home network")).toBeNull();
    expect(screen.queryByText("Signed-in phones and browsers")).toBeNull();
    expect(screen.queryByTestId("server-admin")).toBeNull();
  });

  it("shows the sections as before when the server doesn't answer", async () => {
    await show({ version: new Error("offline"), me: new Error("offline") });
    expect(screen.getByText("Notifications")).toBeTruthy();
    expect(screen.getByText("Clients")).toBeTruthy();
    expect(screen.getByText("Approved phones and browsers")).toBeTruthy();
    expect(screen.queryByTestId("server-admin")).toBeNull();
  });
});

const localOwner = { version: { mode: "local", server: "0.3.11", legal: {} }, me: { role: "owner" } };
const home = { owner_password: true, owner_password_only: true, password: false, passkey: true };

it("explains the Docker override on a Local server", async () => {
  await show({
    ...localOwner,
    "signin-settings": { ...home, home_password: true, home_password_locked: true },
  });
  expect(await screen.findByText("Set by CADENZA_HOME_PASSWORD on the server.")).toBeTruthy();
  expect(screen.getByText(/Without HTTPS/)).toBeTruthy();
  expect(screen.getByRole("switch", { name: /Password on the home network/ }).props.accessibilityState.disabled).toBe(true);
});

it("warns about network access in the confirmation to turn on", async () => {
  await show({ ...localOwner, "signin-settings": { ...home, home_password: false } });
  const toggle = await screen.findByRole("switch", {
    name: /^Password on the home network, Let other devices at home sign in with your password\.$/,
  });
  expect(screen.getAllByText(/^(Data|Security)$/).map((line) => line.props.children)).toEqual(["Data", "Security"]);
  expect(screen.getByText(/Without HTTPS/)).toBeTruthy();
  await fireEvent.press(toggle);
  expect(screen.getByRole("header", { name: "Home sign-in" })).toBeTruthy();
  expect(screen.getByText(/internet.*tunnel or proxy.*Without HTTPS/)).toHaveStyle({ fontWeight: "700" });
});

it("asks for the owner's password to close home sign-in", async () => {
  let saved: unknown;
  await show({
    ...localOwner,
    "signin-settings": () => ({ ...home, home_password: !saved }),
    "signin-settings-change": (options: unknown) => {
      saved = options;
    },
  });
  const name = /^Password on the home network/;
  await fireEvent.press(await screen.findByRole("switch", { name }));
  expect(saved).toBeUndefined();
  expect(screen.queryByText(/Without HTTPS/)).toBeNull();
  await fireEvent.changeText(screen.getByLabelText("Current password"), "test");
  await fireEvent.press(screen.getByRole("button", { name: "Turn off" }));
  expect(saved).toEqual({ body: { home_password: false, current_password: "test" } });
  expect(await screen.findByRole("switch", { name, checked: false })).toBeTruthy();
});

it("explains password sign-in after a passkey and lets the owner turn the saved choice off", async () => {
  let enabled = true;
  await show({
    ...localOwner,
    "signin-settings": () => ({ ...home, owner_password_only: false, home_password: enabled }),
    "signin-settings-change": () => {
      enabled = false;
    },
  });
  const name = /^Password on the home network/;
  const toggle = await screen.findByRole("switch", { name, checked: true });
  expect(screen.getByText(/does nothing right now.*Approve new devices with a code/i)).toBeTruthy();
  await fireEvent.press(toggle);
  await fireEvent.changeText(screen.getByLabelText("Current password"), "test");
  await fireEvent.press(screen.getByRole("button", { name: "Turn off" }));
  expect((await screen.findByRole("switch", { name, checked: false })).props.accessibilityState.disabled).toBe(true);
});

it("reports a saved network choice, not a working password, if a passkey was added during confirmation", async () => {
  let saved = false;
  const shell = await show({
    ...localOwner,
    "signin-settings": () => ({ ...home, owner_password_only: !saved, home_password: saved }),
    "signin-settings-change": () => {
      saved = true;
    },
  });
  await fireEvent.press(await screen.findByRole("switch", { name: /^Password on the home network/ }));
  await fireEvent.changeText(screen.getByLabelText("Current password"), "test");
  await fireEvent.press(screen.getByRole("button", { name: "Turn on" }));
  expect(shell.toast).toHaveBeenCalledWith("Home network setting saved");
  expect(screen.getByText(/does nothing right now.*Approve new devices with a code/i)).toBeTruthy();
});

it("refreshes the home switch when the phone returns to the foreground", async () => {
  const listen = jest.mocked(AppState.addEventListener);
  listen.mockClear();
  let enabled = false;
  await show({
    ...localOwner,
    "signin-settings": () => ({ ...home, home_password: enabled }),
  });
  const name = /^Password on the home network/;
  await screen.findByRole("switch", { name, checked: false });
  enabled = true;
  await act(async () => listen.mock.calls.forEach(([, back]) => back("active")));
  expect(screen.getByRole("switch", { name, checked: true })).toBeTruthy();
});

it.each([
  { mode: "public", role: "member" },
  { mode: "public", role: "admin" },
  { mode: "local", role: "owner" },
])("shows applicable usage for a $mode $role", async ({ mode, role }) => {
  await show({
    version: { ...PUBLIC, mode },
    me: { role },
    usage: usageAtWarning,
  });
  expect(await screen.findByText("8,000 of 10,000")).toBeTruthy();
  expect(screen.getByText(/No limit/)).toBeTruthy();
  expect(screen.getByText(/80%/)).toBeTruthy();
  await fireEvent.press(screen.getByText("Other limits"));
  expect(screen.getByText(/77 live connections/)).toBeTruthy();
  if (mode === "public") expect(await screen.findByText(/Share by email/)).toBeTruthy();
  else expect(screen.queryByText(/Share by email|Send a copy|Send again|others’ artifacts/)).toBeNull();
  if (role === "admin") expect(await screen.findByText(/Invite people to join/)).toBeTruthy();
  else expect(screen.queryByText(/Invite people to join/)).toBeNull();
});

it("refreshes usage when the phone returns to the app", async () => {
  const listen = jest.mocked(AppState.addEventListener);
  listen.mockClear();
  let artifacts = 4;
  await show({ version: PUBLIC, me: { role: "member" }, usage: () => ({ artifacts, max_artifacts: 5, bytes: 0, max_bytes: 0 }) });
  expect(await screen.findByText("4 of 5")).toBeTruthy();
  artifacts = 5;
  await act(async () =>
    listen.mock.calls.forEach(([event, tell]) => {
      if (event === "change") tell("active");
    }),
  );
  expect(screen.getByText("5 of 5")).toBeTruthy();
});

it("keeps the main readings at cell size", async () => {
  await show({ version: PUBLIC, me: { role: "admin" }, usage: usageAtWarning });
  expect(screen.getByText("Stored files")).toHaveStyle({ fontSize: 16, lineHeight: 24 });
});

it("discloses other limits below the warning", async () => {
  await show({ version: PUBLIC, me: { role: "admin" }, usage: usageAtWarning });
  const button = screen.getByRole("button", { name: "Other limits" });
  expect(screen.getAllByText(/80%|Other limits/)[0]).toHaveTextContent(/80%/);
  await fireEvent.press(button);
  expect(button.props.accessibilityState).toMatchObject({ expanded: true });
  expect(screen.getByText(/77 live connections/)).toHaveStyle({ fontSize: 13 });
});

it("says when usage is unavailable", async () => {
  await show({ version: PUBLIC, me: { role: "member" }, usage: undefined });
  expect(screen.getByText("Usage unavailable")).toBeTruthy();
});
