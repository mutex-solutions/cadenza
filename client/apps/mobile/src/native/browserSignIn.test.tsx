import { afterEach, expect, it, jest } from "@jest/globals";
import { networkThatSendsOn } from "../test/sendsOn";
import { signInInBrowser } from "./browserSignIn";

jest.mock("expo-crypto", () => ({
  CryptoDigestAlgorithm: { SHA256: "SHA-256" },
  getRandomBytes: (n: number) => new Uint8Array(n).fill(7),
  digest: async () => new ArrayBuffer(32),
}));
jest.mock("expo-web-browser", () => ({
  // The server's page comes back with a code, and with what the app gave it.
  openAuthSessionAsync: async (page: string) => ({
    type: "success",
    url: `${new URL(page).searchParams.get("app_redirect")}&code=c1`,
  }),
}));
jest.mock("./deviceName", () => ({ deviceName: () => "Pixel (Cadenza app)" }));
jest.mock("./devApp", () => ({ DEV_APP: false }));

afterEach(() => {
  jest.restoreAllMocks();
});

it("redeems the code the browser came back with at the source", async () => {
  const asked = jest
    .spyOn(globalThis, "fetch")
    .mockImplementation(async () => Response.json({ access_token: "a", refresh_token: "r", expires: 9 }));
  expect(await signInInBrowser("https://cz.test")).toEqual({ kind: "app", access: "a", refresh: "r", expiresAt: 9 });
  expect(asked.mock.calls.map(([url, init]) => [url, JSON.parse(String(init?.body)).code])).toEqual([
    ["https://cz.test/api/v1/auth/app/token", "c1"],
  ]);
});

it("redeems it nowhere else, also when the source's answer names another address", async () => {
  const went = networkThatSendsOn();
  await expect(signInInBrowser("https://cz.test")).rejects.toThrow();
  expect(went).toEqual([]);
});

it("redeems it at the address the person chose only, not at another one of the same name", async () => {
  const asked: string[] = [];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (url, init) => {
    asked.push(String(url));
    if (String(url).startsWith("http:") && init?.redirect === "manual")
      return new Response(null, { status: 308, headers: { location: String(url).replace("http:", "https:") } });
    return Response.json({ access_token: "a", refresh_token: "r", expires: 9 });
  });
  await expect(signInInBrowser("http://nas.local")).rejects.toThrow(/sent the app to another address/);
  expect(asked).toEqual(["http://nas.local/api/v1/auth/app/token"]);
});
