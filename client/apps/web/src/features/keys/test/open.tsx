/** The screens about keys as the web app has them, with the real checks, sealing and storage, against the stub server. */
import { act, fireEvent, screen, within } from "@testing-library/react";
import { vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { keyPins } from "@cadenza/key-card";
import { valuesIn, openSealed, formsIn } from "@cadenza/key-card/test/helper";
import { stubPin, stubPlace, type KeyStub } from "@cadenza/key-card/test/stub";
import { fakeFetch, makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { KeySettings } from "../KeySettings.tsx";
import { browserPins } from "../pinStore.ts";

/** Every value typed in a test is one of these, so they can be looked for everywhere. */
export const KEY = "marker-key-9f3a-zq";
export const USER = "marker-user-5b1c-zq";

/** The browser's locks, which its tabs share, and nothing of what an earlier test did. */
export function freshBrowser(): void {
  const request = (_name: string, work: () => Promise<unknown>) => work();
  Object.defineProperty(navigator, "locks", { value: { request }, configurable: true });
  localStorage.clear();
  history.replaceState(null, "", "/settings/agent-keys");
  for (const level of ["log", "info", "warn", "error", "debug"] as const) vi.spyOn(console, level);
}

/** The person compared the words of the stub's computer on this browser some time ago. */
export const compared = () => keyPins.savePin(browserPins, stubPlace, stubPin);
export const isKept = async () => !!(await keyPins.readPin(browserPins, stubPlace));

/** Sealing takes some turns of the loop. */
export const settle = (ms = 40) => act(async () => void (await new Promise((done) => setTimeout(done, ms))));

export function servicesFor(stub: KeyStub) {
  const others = fakeFetch({ "GET /api/v1/me": () => ({ body: { owner_id: stubPlace.account } }) });
  const asked: string[] = [];
  const fetch = async (input: RequestInfo | URL, init: RequestInit = {}) => {
    const path = new URL(String(input), "http://x").pathname;
    const reply = stub.answer(init.method ?? "GET", path, typeof init.body === "string" ? JSON.parse(init.body) : undefined);
    if (!reply) return others.fetch(input, init);
    asked.push(path);
    return new Response(JSON.stringify(reply.body), { status: reply.status });
  };
  const { services } = makeServices({}, { fetch: fetch as typeof globalThis.fetch });
  services.client = { ...services.client, baseUrl: stubPlace.server };
  heardFeatures(services.client, ["agent-keys-v3"]);
  return { services, asked };
}

export async function openKeys(stub: KeyStub, part?: string) {
  const { services } = servicesFor(stub);
  const view = renderWith(<KeySettings part={part} />, services);
  await settle();
  return view;
}

export const press = async (name: string | RegExp) => {
  fireEvent.click(screen.getByRole("button", { name }));
  await settle();
};
export const enter = (label: string, text: string) => {
  const input = screen.getByLabelText<HTMLInputElement>(label, { selector: "input" });
  fireEvent.focus(input);
  fireEvent.input(input, { target: { value: text } });
  return input;
};
export const hideTab = (hidden: boolean) =>
  act(async () => {
    Object.defineProperty(document, "hidden", { value: hidden, configurable: true });
    document.dispatchEvent(new Event("visibilitychange"));
  });
export const headline = () => within(screen.getByRole("article")).getAllByRole("heading")[0]!;
export const card = () => screen.getByRole("article").textContent;

/** What the computer reads in the last answer that was sent. */
export async function lastAnswer(stub: KeyStub, request: string) {
  const { sealed, duration } = stub.sent.at(-1)!.body as { sealed: string; duration: number };
  return { duration, values: valuesIn(await openSealed(sealed, request), request, duration) };
}

/** Everywhere a value could have stayed: what was sent, what the browser keeps, the page, its address and its log. */
export function leaks(stub: KeyStub): string[] {
  const logged = (["log", "info", "warn", "error", "debug"] as const).flatMap((l) => vi.mocked(console[l]).mock.calls);
  const fields = [...document.querySelectorAll("input")].map((i) => i.value);
  const all = [
    stub.sent,
    { ...localStorage },
    { ...sessionStorage },
    document.documentElement.outerHTML,
    fields,
    location.href,
    logged.map(String),
  ];
  return [KEY, USER].flatMap((value) => formsIn(JSON.stringify(all), value));
}
