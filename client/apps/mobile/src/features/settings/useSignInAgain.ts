import { useShell } from "../../app/shell";
import { useApp } from "../../context";

/** What a too-old sign-in is offered: sign this source out and open Sources to sign in to it again. */
export function useSignInAgain(): () => Promise<void> {
  const { sourceId } = useApp();
  const { sources, nav } = useShell();
  return async () => {
    await sources.signOut(sourceId, true);
    nav({ type: "push", screen: { name: "sources" } });
  };
}
