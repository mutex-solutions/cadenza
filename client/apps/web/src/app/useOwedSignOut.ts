// The session of this browser by its CSRF value, and telling a server that was away that somebody signed out.
import { useEffect, useState } from "react";
import { csrfFromCookies, type Client, type Output } from "@cadenza/app-transport";
import { OWED_KEY, read, SESSION_KEY, write } from "./kept.ts";
import { quietly } from "./staleChunks.ts";

export const cookieValue = () => csrfFromCookies(document.cookie);

/** Remembers the session for a sign-out while the server is away; one whose cookie the page can read needs no note. */
export const noteSession = (me: Output<"me">) => write(SESSION_KEY, cookieValue() ? null : (me.csrf ?? null));

/** The session is to end, until the server has heard of it: the page may be closed before that. */
export const oweSignOut = () => write(OWED_KEY, cookieValue() ?? read(SESSION_KEY));

/**
 * While nobody is shown as signed in but the server still has the session, it hears of the sign-out as soon as it answers.
 * A page that couldn't open then checks again; for the sign-in page, the number returned goes up.
 */
export function useOwedSignOut(client: Client, auth: string, check: () => Promise<void>): number {
  const [back, setBack] = useState(0);
  useEffect(() => {
    if ((auth !== "login" && auth !== "error") || !read(OWED_KEY)) return;
    let stop: (() => void) | undefined;
    let live = true;
    const heard = () => (auth === "error" ? void check() : setBack((n) => n + 1));
    void quietly(() => import("./signedOut.ts")).then(
      (m) => {
        if (live) stop = m.endOwedLater(() => m.endOwedSession(client, cookieValue()), heard);
      },
      () => undefined,
    );
    return () => {
      live = false;
      stop?.();
    };
  }, [auth, check, client]);
  return back;
}
