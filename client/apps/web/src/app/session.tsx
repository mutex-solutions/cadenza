import { createContext, useContext } from "react";

/** The signed-in session, for screens that sign out. */
export interface Session {
  logout: () => void;
  /** The account was just deleted: signs out and forgets what this browser kept of it. */
  accountDeleted: () => void;
}

const Ctx = createContext<Session>({ logout: () => {}, accountDeleted: () => {} });
export const SessionProvider = Ctx.Provider;

export function useSession(): Session {
  return useContext(Ctx);
}
