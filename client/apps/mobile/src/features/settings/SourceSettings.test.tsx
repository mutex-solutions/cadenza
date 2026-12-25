import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Linking } from "react-native";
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
  const { Wrapper } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client}>
        <SourceSettings name="Work" many={many} hasClient />
      </InSource>
    </Wrapper>,
  );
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
