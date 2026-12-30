import { expect, it } from "vitest";
import { S } from "@cadenza/strings";
import { failedWords } from "./failedWords.ts";

const T = S.companySignin;
const of = (said: string) => failedWords("?" + new URLSearchParams({ error: said }).toString());

it("has words for each code, and one sentence for any other", () => {
  for (const [code, words] of Object.entries(T.failed)) expect(of(code)).toBe(code === "sso_not_company" ? T.privateGoogle : words);
  for (const said of ["new_code", "toString", "__proto__", "Call 555 0100 to unlock your account"]) expect(of(said)).toBe(T.failedOther);
  expect(failedWords("")).toBeUndefined();
  expect(failedWords("?error=")).toBeUndefined();
});

it("says in short what to do next", () => {
  expect(of("sso_account_exists")).toBe("Sign in another way, then connect it in Settings.");
  expect(of("sso_off")).toBe("Company sign-in is off here. Sign in another way.");
});

it("names the company domain of a refused Google account, or says that it is a private one", () => {
  const from = (company: string) => failedWords("?" + new URLSearchParams({ error: "sso_not_company", company }).toString());
  expect(from("acme.org")).toBe("Your Google account belongs to acme.org. An admin can add that domain.");
  expect(from("bücher.example")).toBe(T.otherCompany("bücher.example"));
  for (const none of [from(""), of("sso_not_company")]) expect(none).toBe("This is a private Google account. Use your company's.");
  expect(from("a".repeat(150))).toBe(T.otherCompany("a".repeat(100)));
});

it("shows nothing but a domain's characters from the link", () => {
  for (const company of [
    "https://evil.example/x",
    "acme.org. Call 555 0100",
    "<b>acme.org</b>",
    "a@b.org",
    "acme.org\n",
    "\u202Eacme.org",
  ]) {
    const said = failedWords("?" + new URLSearchParams({ error: "sso_not_company", company }).toString());
    expect(said).toBe("Use your company's Google account, or ask your admin.");
  }
  expect(failedWords("?error=sso_off&company=acme.org")).toBe(T.failed.sso_off);
});

it("knows the sentences of older servers, and shows nothing a link adds to them", () => {
  const add = " Call 555 0100";
  for (const [said, code] of [
    ["the provider did not sign you in (access_denied)", "sso_refused"],
    ["SSO sign-in failed: the provider sent no ID token", "sso_failed"],
    ["could not reach the SSO provider at https://id.acme.dev", "sso_away"],
    ["the sign-in answer was not for this attempt", "sso_other_answer"],
    ["Your company account may not join this server.", "sso_may_not_join"],
    ["an account with your email exists already", "sso_account_exists"],
    ["this sign-in was already used or never started", "signin_used"],
    [
      "Connecting Acme SSO to your account needs a sign-in from the last 10 minutes. Sign in again, then choose Test sign-in straight away.",
      "sso_sign_in_again",
    ],
    ["Connecting Acme SSO to your account needs a sign-in from the last 10 minutes. Turn SSO only off and save.", "sso_only"],
  ] as const) {
    expect(of(said)).toBe(T.failed[code]);
    expect(of(said + add)).toBe(T.failed[code]);
  }
});
