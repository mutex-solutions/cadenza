/** A made-up server with one computer and requests its helper really signed, and what this phone sent to it and kept. */
import { jest } from "@jest/globals";
import { act } from "@testing-library/react-native";
import { AppState, type AppStateStatus } from "react-native";
import { heardFeatures } from "@cadenza/app-state";
import { ApiError, type Client } from "@cadenza/app-transport";
import type { KeyHelperRow, KeyRequestRow, KeyRun } from "@cadenza/app-transport/keysApi";
import { keyPins } from "@cadenza/key-card";
import { fakeKeyCard } from "@cadenza/key-card/test/fake";
import { noteMocks } from "../../../test/noteMocks";
import { shellOf } from "../../../test/shellSources";
import { InSource } from "../../../test/source";
import type { ReactNode } from "react";

type Kind = Parameters<typeof fakeKeyCard>[0];
export const KEY_SERVER = "https://cadenza.example";
const PIN_STORE = {
  get: async (k: string) => noteMocks.flags.get(k),
  set: async (k: string, v: string) => void noteMocks.flags.set(k, v),
  remove: async (k: string) => void noteMocks.flags.delete(k),
};

export const aRun = (run: Partial<KeyRun>): KeyRun => ({
  attempt: 1,
  kind: "auto",
  at: 0,
  reported: 0,
  launched: true,
  result: "worked",
  code: 0,
  argv: [],
  program: run.argv ? `/usr/bin/${run.argv[0]}` : "",
  folder: "",
  cut: false,
  reason: "",
  page: "",
  submitted: false,
  ...run,
});

export function keyServer(kind: Kind, change: Partial<KeyRequestRow> = {}) {
  const made = fakeKeyCard(kind, true);
  const { machine, account } = made.expected;
  const asked = made.row.asked;
  const row: KeyRequestRow = { ...made.row, ...change };
  const helper: KeyHelperRow = {
    machine,
    name: row.name,
    helper_id: row.helper_id,
    state: "allowed",
    round: 1,
    statement: made.pair.body,
    sig: made.pair.sig,
  };
  const sent: { name: string; body?: unknown }[] = [];
  const state = { rows: [row], helpers: [helper], fails: {} as Record<string, unknown> };
  const find = (id: string) => state.rows.find((r) => r.id === id);
  const answers: Record<string, (id: string, body: Record<string, unknown>) => unknown> = {
    version: () => ({ features: made.features }),
    me: () => ({ owner_id: account }),
    "key-requests": () => ({ requests: state.rows }),
    "key-request": (id) => find(id) ?? new ApiError("not_found", "no such request", 404),
    "key-helpers": () => ({ helpers: state.helpers }),
    "key-answer": (id, body) => {
      const until = body.duration ? asked + Number(body.duration) : 0;
      Object.assign(find(id) ?? {}, { state: "sent", mine: true, given: asked, duration: body.duration, until });
      return { state: "sent" };
    },
    "key-refuse": (id) => (Object.assign(find(id) ?? {}, { state: "closed", result: "refused", closed: asked }), { state: "closed" }),
    "key-stop": (id) => (Object.assign(find(id) ?? {}, { state: "closed", result: "stopped", closed: asked }), { state: "closed" }),
    "key-done": (id) => (Object.assign(find(id) ?? {}, { state: "closed", result: "done", closed: asked }), { state: "closed" }),
    "key-helper-approve": () => ((helper.state = "allowed"), { state: "allowed" }),
    "key-helper-block": () => ((helper.state = "blocked"), { state: "blocked" }),
    "key-helper-nomatch": () => ((helper.state = "nomatch"), { state: "nomatch" }),
    "key-helper-remove": () => ((helper.state = "removed"), { state: "removed" }),
  };
  const call = jest.fn(async (name: string, options: { params?: Record<string, string>; body?: Record<string, unknown> } = {}) => {
    sent.push({ name, body: options.body });
    const failure = state.fails[name];
    if (failure) throw failure;
    const answer = answers[name]?.(options.params?.id ?? "", options.body ?? {});
    if (answer === undefined) throw new Error(`no answer for ${name}`);
    if (answer instanceof Error) throw answer;
    // As it comes over the network: a later change of the row changes nothing that was read.
    return JSON.parse(JSON.stringify(answer)) as unknown;
  });
  const client = { call, baseUrl: KEY_SERVER } as unknown as Client;
  heardFeatures(client, made.features);
  return {
    ...made,
    row,
    helper,
    state,
    sent,
    client,
    /** As if its words had been compared on this phone. */
    compare: () => keyPins.savePin(PIN_STORE, { account, machine }, made.pin),
    pinNames: () => [...noteMocks.flags.keys()].filter((k) => k.startsWith("cadenza.key-pin.")),
    /** The bodies of what was sent with this name. */
    bodies: (name: string) => sent.filter((s) => s.name === name).map((s) => s.body as Record<string, never>),
  };
}

export function InKeySource(props: { client: Client; children: ReactNode }) {
  const [{ Wrapper }] = [shellOf([])];
  return (
    <Wrapper>
      <InSource client={props.client} serverUrl={KEY_SERVER}>
        {props.children}
      </InSource>
    </Wrapper>
  );
}

/** The phone puts the app in front or behind, and Android takes the focus of its window. */
export function fakeAppState() {
  const heard: [string, (state: AppStateStatus) => void][] = [];
  jest.spyOn(AppState, "addEventListener").mockImplementation(((type: string, tell: (state: AppStateStatus) => void) => {
    const entry: (typeof heard)[number] = [type, tell];
    heard.push(entry);
    return { remove: () => void heard.splice(heard.indexOf(entry), 1) };
  }) as never);
  const set = (state: AppStateStatus) => Object.assign(AppState, { currentState: state });
  set("active");
  const tell = (type: string, state: AppStateStatus) =>
    act(async () => {
      set(state);
      for (const [t, f] of [...heard]) if (t === type) f(state);
    });
  return {
    to: (state: AppStateStatus) => tell("change", state),
    blur: () => tell("blur", "active"),
    focus: () => tell("focus", "active"),
    listeners: () => heard.length,
  };
}
