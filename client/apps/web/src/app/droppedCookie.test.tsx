/** Signing in where the browser drops the session's cookie: the server says yes, and the next question that nobody is in. */
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it } from "vitest";
import { S } from "@cadenza/strings";
import { App } from "./App.tsx";
import { libPage, makeServices, renderWith, type Routes } from "./test/helpers.tsx";
import "./test/screens.ts";

const API = "https://api.home.lan";
const nobody = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials", fix: "log in" } } };
const password = "a long password";

/** The app at its own address, with the API at another one unless said otherwise. */
function open(routes: Routes = {}, baseUrl = API) {
  const s = makeServices(
    {
      "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "public", setup_needed: false } }),
      "GET /api/v1/me": () => nobody,
      "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
      "POST /api/v1/auth/login": () => ({ body: { token: "t", expires: 1 } }),
      "POST /api/v1/auth/email/finish": () => ({ body: { token: "t" } }),
      "GET /api/v1/library": () => libPage([]),
      ...routes,
    },
    { baseUrl },
  );
  renderWith(<App />, s.services);
  return s;
}
const signIn = async () => {
  fireEvent.change(await screen.findByLabelText("Password"), { target: { value: password } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
};
const said = () => screen.findByText(S.signin.noCookie);

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  history.replaceState(null, "", "/");
});
afterEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  history.replaceState(null, "", "/");
});

it("the form says that the browser keeps no cookie for the two addresses, only after signing in", async () => {
  open();
  await screen.findByLabelText("Password");
  expect(screen.queryByText(S.signin.noCookie)).toBeNull();
  await signIn();
  expect((await said()).getAttribute("role")).toBe("alert");
  expect(screen.getByRole("button", { name: "Sign in with the password" })).toBeTruthy();
});

it.each(["return=%2Fsettings", "app_challenge=c&app_redirect=cadenza%3A%2F%2Fsignin"])(
  "is said where the sign-in leads elsewhere too: %s",
  async (search) => {
    history.replaceState(null, "", `/signin?${search}`);
    open();
    await signIn();
    expect(await said()).toBeTruthy();
  },
);

it("an emailed link ends at the form that says it", async () => {
  history.replaceState(null, "", "/signin/email#token=tok1");
  open();
  expect(await said()).toBeTruthy();
  expect(screen.getByRole("heading", { name: "Sign in" })).toBeTruthy();
});

it("is said after the first password was set", async () => {
  let set = false;
  open({
    "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, mode: "public", setup_needed: !set } }),
    "POST /api/v1/auth/setup": () => {
      set = true;
      return { body: { token: "t", expires: 1 } };
    },
  });
  fireEvent.change(await screen.findByLabelText("Password"), { target: { value: password } });
  fireEvent.change(screen.getByLabelText("Type it again"), { target: { value: password } });
  fireEvent.click(screen.getByRole("button", { name: "Save password" }));
  expect(await said()).toBeTruthy();
});

it("a wrong password says only that", async () => {
  const { f } = open({
    "POST /api/v1/auth/login": () => ({ status: 401, body: { error: { kind: "unauthorized", message: "wrong password" } } }),
  });
  await signIn();
  expect(await screen.findByText(/wrong password/i)).toBeTruthy();
  expect(f.of("POST", API + "/api/v1/auth/login")).toHaveLength(1);
  expect(screen.queryByText(S.signin.noCookie)).toBeNull();
});

it("a page and a server at one address say nothing of two", async () => {
  const { f } = open({}, "");
  await signIn();
  await waitFor(() => expect(f.of("GET", "/api/v1/me").length).toBeGreaterThan(1));
  await screen.findByRole("button", { name: "Sign in with the password" });
  expect(screen.queryByText(S.signin.noCookie)).toBeNull();
});
