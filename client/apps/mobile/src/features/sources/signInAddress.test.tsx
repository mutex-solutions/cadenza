// Where the requests of signing in go, with the app's own client: to the address the person chose, or its https one.
import { afterEach, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { SafeArea } from "../../test/safeArea";
import { SignInScreen } from "./SignInScreen";

jest.mock("expo-crypto", () => ({
  CryptoDigestAlgorithm: { SHA256: "SHA-256" },
  getRandomBytes: (n: number) => new Uint8Array(n),
  digest: async () => new ArrayBuffer(32),
}));
let mockOpened = () => {};
jest.mock("expo-web-browser", () => ({
  openAuthSessionAsync: async (page: string) => {
    mockOpened();
    return { type: "success", url: `${new URL(page).searchParams.get("app_redirect")}&code=c1` };
  },
}));
jest.mock("../../native/devApp", () => ({ DEV_APP: false }));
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

function changing(answers: Record<string, unknown> = PUBLIC) {
  let secure = false;
  const requests: string[] = [];
  const told = web(answers, (at) => {
    requests.push(at.href);
    return secure && at.protocol === "http:" ? at.href.replace("http:", "https:") : undefined;
  });
  return { told, requests, upgrade: () => (secure = true) };
}

it("checks the same server again when it starts using https before the password", async () => {
  const server = changing();
  const done = await connect("http://nas.local");
  await screen.findByTestId("use-password");
  server.upgrade();
  await withPassword();
  await waitFor(() => expect(done).toHaveBeenCalledWith("https://nas.local", { kind: "password", token: "tok" }, expect.anything()));
  expect(server.told).toEqual(["https://nas.local auth/login"]);
  expect(server.requests).toContain("https://nas.local/api/v1/auth/methods");
});

it.each(["email", "code"])("keeps the email attempt when https starts before sending the %s", async (step) => {
  const server = changing();
  const done = await connect("http://nas.local");
  await fireEvent.press(await screen.findByRole("button", { name: "Sign in with an email code" }));
  await fireEvent.changeText(await screen.findByTestId("code-email"), "ana@example.com");
  if (step === "email") server.upgrade();
  await fireEvent.press(screen.getByTestId("send-code"));
  await fireEvent.changeText(await screen.findByTestId("email-code"), "123456");
  server.upgrade();
  await fireEvent.press(screen.getByTestId("code-signin"));
  await waitFor(() => expect(done).toHaveBeenCalledWith("https://nas.local", expect.objectContaining({ access: "a" }), expect.anything()));
  expect(server.told).toEqual([`${step === "email" ? "https" : "http"}://nas.local auth/email`, "https://nas.local auth/app/token"]);
});

it("checks again when https starts while asking for sign-in methods", async () => {
  let first = true;
  const told = web(PUBLIC, (at) => {
    if (first) {
      first = false;
      return;
    }
    return at.protocol === "http:" ? at.href.replace("http:", "https:") : undefined;
  });
  await connect("http://nas.local");
  await withPassword();
  expect(told).toEqual(["https://nas.local auth/login"]);
});

it("keeps the approval request when https starts before the poll", async () => {
  let secure = false;
  const told = web(LOCAL, (at) => {
    if (secure && at.protocol === "http:") return at.href.replace("http:", "https:");
    if (at.pathname.endsWith("/requests")) secure = true;
    return undefined;
  });
  const done = await connect("http://nas.local");
  await waitFor(() => expect(done).toHaveBeenCalledWith("https://nas.local", expect.objectContaining({ token: "tok" }), expect.anything()));
  expect(told).toEqual(["http://nas.local trusted-devices/requests", "https://nas.local trusted-devices/requests/r1/poll"]);
});

it("checks again before redeeming a code when https starts while the browser is open", async () => {
  const server = changing();
  mockOpened = server.upgrade;
  const done = await connect("http://nas.local");
  await fireEvent.press(await screen.findByTestId("signin-browser"));
  await waitFor(() => expect(done).toHaveBeenCalledWith("https://nas.local", expect.objectContaining({ access: "a" }), expect.anything()));
  expect(server.told).toEqual(["https://nas.local auth/app/token"]);
});

it("does not follow a second name during a later https check", async () => {
  let secure = false;
  const names = new Set<string>();
  const told = web(PUBLIC, (at) => {
    names.add(at.hostname);
    if (!secure || at.hostname !== "nas.local") return undefined;
    return at.protocol === "http:" ? at.href.replace("http:", "https:") : `https://other.example${at.pathname}`;
  });
  await connect("http://nas.local");
  await screen.findByTestId("use-password");
  secure = true;
  await withPassword();
  expect(await screen.findByText(AWAY)).toBeTruthy();
  expect([...names]).toEqual(["nas.local"]);
  expect(told).toEqual([]);
});

it("does not send a password if the https server no longer offers it", async () => {
  const answers = { ...PUBLIC, "auth/methods": { ...PUBLIC["auth/methods"] } };
  const server = changing(answers);
  const done = await connect("http://nas.local");
  await screen.findByTestId("use-password");
  server.upgrade();
  answers["auth/methods"].password = false;
  await withPassword();
  expect(await screen.findByText(AWAY)).toBeTruthy();
  expect(server.requests).toContain("https://nas.local/api/v1/auth/methods");
  expect(server.told).toEqual([]);
  expect(done).not.toHaveBeenCalled();
});

it("takes back the note about an unencrypted connection when https starts before a password that needs a passkey too", async () => {
  const server = changing({ ...PUBLIC, "auth/login": { second_factor: true } });
  await connect("http://nas.local");
  await screen.findByTestId("use-password");
  expect(screen.getByText(/isn't encrypted/)).toBeTruthy();
  server.upgrade();
  await withPassword();
  await screen.findByTestId("signin-browser");
  expect(screen.queryByText(/isn't encrypted/)).toBeNull();
});

it("sends nothing if the https server is of another kind", async () => {
  const answers = { ...PUBLIC };
  const server = changing(answers);
  const done = await connect("http://nas.local");
  await screen.findByTestId("use-password");
  server.upgrade();
  answers.version = LOCAL.version;
  await withPassword();
  expect(await screen.findByText(AWAY)).toBeTruthy();
  expect(server.told).toEqual([]);
  expect(done).not.toHaveBeenCalled();
});

it("does not send an email address if the https server no longer takes email codes", async () => {
  const answers = { ...PUBLIC, "auth/methods": { ...PUBLIC["auth/methods"] } };
  const server = changing(answers);
  const done = await connect("http://nas.local");
  await fireEvent.press(await screen.findByRole("button", { name: "Sign in with an email code" }));
  await fireEvent.changeText(await screen.findByTestId("code-email"), "ana@example.com");
  server.upgrade();
  answers["auth/methods"].email_code = false;
  await fireEvent.press(screen.getByTestId("send-code"));
  expect(await screen.findByText(AWAY)).toBeTruthy();
  expect(server.told).toEqual([]);
  expect(done).not.toHaveBeenCalled();
});

it("goes on at https on another port, and says which address the person gave", async () => {
  let secure = false;
  const told = web(PUBLIC, (at) => (secure && at.protocol === "http:" ? `https://nas.local:8443${at.pathname}` : undefined));
  const done = await connect("http://nas.local:8080");
  await screen.findByTestId("use-password");
  secure = true;
  await withPassword();
  await waitFor(() => expect(done).toHaveBeenCalledTimes(1));
  expect(done.mock.calls[0]).toEqual([
    "https://nas.local:8443",
    { kind: "password", token: "tok" },
    expect.anything(),
    "http://nas.local:8080",
  ]);
  expect(told).toEqual(["https://nas.local:8443 auth/login"]);
});

/** A server that starts using https once the phone has asked to be approved. */
function secureOnceAsked(answers: Record<string, unknown>, seen: (at: URL) => void = () => undefined) {
  let secure = false;
  return web(answers, (at) => {
    seen(at);
    if (secure && at.protocol === "http:") return at.href.replace("http:", "https:");
    if (at.pathname.endsWith("/requests")) secure = true;
    return undefined;
  });
}

it("takes back the note about an unencrypted connection while a phone waits at https by now", async () => {
  secureOnceAsked({ ...LOCAL, "trusted-devices/requests/r1/poll": { status: "denied" } });
  await connect("http://nas.local");
  expect(await screen.findByText(/The request was denied/)).toBeTruthy();
  expect(screen.queryByText(/isn't encrypted/)).toBeNull();
});

it("signs a phone out of an account that isn't the person's at the https address only", async () => {
  const out: string[] = [];
  const poll = { status: "approved", token: "tok", device_id: "d1", account: "ana@example.com" };
  secureOnceAsked(
    { ...PUBLIC, "trusted-devices/requests": LOCAL["trusted-devices/requests"], "trusted-devices/requests/r1/poll": poll },
    (at) => {
      if (at.pathname.endsWith("/logout")) out.push(at.origin);
    },
  );
  await connect("http://nas.local");
  await fireEvent.press(await screen.findByTestId("use-device-code"));
  await fireEvent.press(await screen.findByTestId("device-not-me"));
  await waitFor(() => expect(out).toEqual(["https://nas.local"]));
});
