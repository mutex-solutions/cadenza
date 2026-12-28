import type { ReactNode } from "react";
import { jest } from "@jest/globals";
import { ApiError, type Client } from "@cadenza/app-transport";
import { AppContext, type AppContextValue } from "../context";

/** A fake API client: answers holds one reply (or a function of the call's options) per endpoint. */
export function fakeClient(answers: Record<string, unknown>) {
  const call = jest.fn(async (name: string, opts?: unknown) => {
    // Every server answers this one; an older one names no features.
    const a = name === "version" && !(name in answers) ? {} : answers[name];
    if (a instanceof Error) throw a;
    return typeof a === "function" ? (a as (o: unknown) => unknown)(opts) : a;
  });
  return { client: { call } as unknown as Client, call };
}

/** A server that knows only these calls: it answers any other as an older one does. */
export const serverOf = (answers: Record<string, unknown>) =>
  fakeClient(
    new Proxy(answers, { get: (all, name: string) => (name in all ? all[name] : new ApiError("not_found", "no such API call", 404)) }),
  );

/** Renders children inside one source, as the screens under SourceScope see it. */
export function InSource(props: {
  client: Client;
  children: ReactNode;
  trustedDeviceId?: string;
  sourceId?: string;
  serverUrl?: string;
  devices?: AppContextValue["devices"];
}) {
  const value = {
    sourceId: props.sourceId ?? "home",
    client: props.client,
    serverUrl: props.serverUrl ?? "http://cz.local",
    trustedDeviceId: props.trustedDeviceId,
    devices: props.devices ?? { get: async () => null },
    nav: () => undefined,
    // A screen that follows changes on its own gets an engine that tells none.
    sync: { onChange: () => () => undefined },
  } as unknown as AppContextValue;
  return <AppContext.Provider value={value}>{props.children}</AppContext.Provider>;
}
