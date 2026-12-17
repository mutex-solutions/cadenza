import { createContext, useContext } from "react";

/** The signed-in session, for screens that sign out. */
export interface Session {
  logout: () => void;
}

const Ctx = createContext<Session>({ logout: () => {} });
export const SessionProvider = Ctx.Provider;

export function useSession(): Session {
  return useContext(Ctx);
}
