import { createContext, useContext } from "react";

/** The current sign-in. Its role is unknown when the app opened offline. */
export interface Session {
  role?: string;
  logout: () => void;
  /** The account was just deleted: signs out and forgets what this browser kept of it. */
  accountDeleted: () => void;
}

const Ctx = createContext<Session>({ logout: () => {}, accountDeleted: () => {} });
export const SessionProvider = Ctx.Provider;

export function useSession(): Session {
  return useContext(Ctx);
}
