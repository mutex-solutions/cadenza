/** Whether somebody who just signed in is asked for their @name before the library, and that screen. */
import type { ReactElement } from "react";
import { knowsNames } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { NameScreen } from "./NameScreen.tsx";

/** Undefined for everybody but a new account that came for nothing else. */
export async function afterSignUp(client: Client, role: string | undefined, onDone: () => void): Promise<ReactElement | undefined> {
  const people = await client.call("people");
  if (!knowsNames(people) || !people.ask_handle || people.handle) return undefined;
  if (location.pathname !== "/" || location.search) {
    // They came by a link: that is what they get. The line before their first share asks instead.
    client.call("people-set", { body: { handle_seen: true } }).catch(() => undefined);
    return undefined;
  }
  return <NameScreen people={people} owner={role === "owner"} onDone={onDone} />;
}
