// Where the requests of signing in go, with the app's own client: to the address the person chose, or its https one.
import { afterEach, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { SafeArea } from "../../test/safeArea";
import { SignInScreen } from "./SignInScreen";

jest.mock("../../native/browserSignIn", () => ({ signInInBrowser: jest.fn() }));
jest.mock("../../native/deviceName", () => ({ deviceName: () => "Pixel" }));
jest.mock("../../native/appKey", () => ({ newAppKey: () => "k".repeat(64) }));
jest.mock("../../native/installId", () => ({ installIdFor: async () => "install" }));
jest.mock("../../native/discovery", () => ({ useDiscovery: () => ({ servers: [], failed: false }) }));

const AWAY = /This server sent the app to another address/;

/** A web of one server's answers by path; `to` says where a request is sent on to. Gives what each address was told. */
function web(answers: Record<string, unknown>, to: (at: URL) => string | undefined) {
  const told: string[] = [];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    let at = new URL(String(input));
    for (;;) {
      if (init?.body) told.push(`${at.origin} ${at.pathname.replace("/api/v1/", "")}`);
      const location = to(at);
      if (!location) break;
      if (init?.redirect === "manual") return new Response(null, { status: 308, headers: { location } });
      at = new URL(location);
    }
    const answer = answers[at.pathname.replace("/api/v1/", "")];
    return answer ? Response.json(answer) : Response.json({ error: { kind: "not_found", message: "no" } }, { status: 404 });
  });
  return told;
}

const LOCAL = {
  version: { mode: "local", server: "0.3.20", api: 1 },
  "auth/methods": { password: true },
  "auth/login": { token: "tok" },
  "trusted-devices/requests": { request_id: "r1", code: "KQ7-4XM", secret: "s", expires: Date.now() + 600_000 },
  "trusted-devices/requests/r1/poll": { status: "approved", token: "tok", device_id: "d1" },
};
const PUBLIC = {
  version: { mode: "public", server: "0.3.20", api: 1 },
  "auth/methods": { password: true, email_code: true },
  "auth/login": { token: "tok" },
  "auth/email": { attempt: "a1", resend_in: 30 },
  "auth/app/token": { access_token: "a", refresh_token: "r", expires: 9 },
};

async function connect(address: string) {
  const onDone = jest.fn(async (_url: string, _token: unknown, _also: unknown) => undefined);
  await render(<SignInScreen onDone={onDone} onCancel={() => undefined} />, { wrapper: SafeArea });
  await fireEvent.changeText(screen.getByLabelText("Type the address"), address);
  await fireEvent.press(screen.getByTestId("connect-continue"));
  return onDone;
}
async function withPassword() {
  await fireEvent.press(await screen.findByTestId("use-password"));
  await fireEvent.changeText(await screen.findByTestId("password"), "hunter2");
  await fireEvent.press(screen.getByTestId("login"));
}

afterEach(() => {
  jest.restoreAllMocks();
});

it("starts again at a server's https address, and types nothing into the one before", async () => {
  const told = web(PUBLIC, (at) => (at.protocol === "http:" ? at.href.replace("http:", "https:") : undefined));
  const onDone = await connect("http://nas.local");
  await screen.findByTestId("use-password");
  expect(screen.queryByText(/isn't encrypted/)).toBeNull();
  await withPassword();
  await waitFor(() => expect(onDone).toHaveBeenCalledWith("https://nas.local", { kind: "password", token: "tok" }, expect.anything()));
  expect(told).toEqual(["https://nas.local auth/login"]);
});

it("approves this phone at a server's https address", async () => {
  const told = web(LOCAL, (at) => (at.protocol === "http:" ? at.href.replace("http:", "https:") : undefined));
  const onDone = await connect("http://nas.local");
  await waitFor(() =>
    expect(onDone).toHaveBeenCalledWith("https://nas.local", expect.objectContaining({ token: "tok" }), expect.anything()),
  );
  expect(told).toEqual(["https://nas.local trusted-devices/requests", "https://nas.local trusted-devices/requests/r1/poll"]);
});

it("goes on at the address a server moved to, and names it before anything is typed", async () => {
  const told = web(PUBLIC, (at) => (at.hostname === "nas.local" ? `https://notes.example.com${at.pathname}` : undefined));
  const onDone = await connect("https://nas.local");
  expect(await screen.findByText("This server's address is now notes.example.com.")).toBeTruthy();
  await withPassword();
  await waitFor(() => expect(onDone).toHaveBeenCalledTimes(1));
  // With the address the person gave: a source they have from there moves along.
  expect(onDone.mock.calls[0]).toEqual([
    "https://notes.example.com",
    { kind: "password", token: "tok" },
    expect.anything(),
    "https://nas.local",
  ]);
  expect(told).toEqual(["https://notes.example.com auth/login"]);
});

it("takes the sign-in page of a Wi-Fi for no server", async () => {
  web({}, (at) => (at.hostname === "nas.local" ? "https://portal.hotel.example/login" : undefined));
  await connect("https://nas.local");
  expect(await screen.findByText("Couldn't reach this server. Check the address and try again.")).toBeTruthy();
  expect(screen.queryByText(/portal/)).toBeNull();
  expect(screen.getByRole("header", { name: "Connect your server" })).toBeTruthy();
});

/** Sends only what matches on, to another address. */
const away = (path: RegExp) => (at: URL) =>
  at.hostname === "nas.local" && path.test(at.pathname) ? `https://other.example${at.pathname}` : undefined;

it("sends a password nowhere else", async () => {
  const told = web(PUBLIC, away(/login$/));
  const onDone = await connect("https://nas.local");
  await withPassword();
  expect(await screen.findByText(AWAY)).toBeTruthy();
  expect(told).toEqual(["https://nas.local auth/login"]);
  expect(onDone).not.toHaveBeenCalled();
});

it("sends an email address and its code nowhere else", async () => {
  let path = /email$/;
  const told = web(PUBLIC, (at) => away(path)(at));
  const onDone = await connect("https://nas.local");
  await fireEvent.press(await screen.findByRole("button", { name: "Sign in with an email code" }));
  await fireEvent.changeText(await screen.findByTestId("code-email"), "ana@example.com");
  await fireEvent.press(screen.getByTestId("send-code"));
  expect(await screen.findByText(AWAY)).toBeTruthy();
  expect(told.splice(0)).toEqual(["https://nas.local auth/email"]);
  path = /token$/;
  await fireEvent.press(screen.getByTestId("send-code"));
  await fireEvent.changeText(await screen.findByTestId("email-code"), "123456");
  await fireEvent.press(screen.getByTestId("code-signin"));
  await waitFor(() => expect(told).toContain("https://nas.local auth/app/token"));
  expect(await screen.findByText(AWAY)).toBeTruthy();
  expect(told.filter((t) => !t.startsWith("https://nas.local "))).toEqual([]);
  expect(onDone).not.toHaveBeenCalled();
});

it("sends what a waiting phone proves itself with nowhere else", async () => {
  const told = web(LOCAL, away(/poll$/));
  const onDone = await connect("https://nas.local");
  expect(await screen.findByText(AWAY)).toBeTruthy();
  expect(told).toEqual(["https://nas.local trusted-devices/requests", "https://nas.local trusted-devices/requests/r1/poll"]);
  expect(onDone).not.toHaveBeenCalled();
});
