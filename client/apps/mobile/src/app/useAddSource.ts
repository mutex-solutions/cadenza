/** What a finished sign-in does: keeps the source, goes back to where the person was, and shows a new account its @name. */
import type { SourceToken } from "../lib/sourceStore";
import type { Screen } from "../lib/nav";
import { inTime, nameToAsk } from "./nameToAsk";
import { useShell } from "./shell";
import { useAlso, type Also } from "./useAlso";

export function useAddSource(top: Screen): (url: string, token: SourceToken, also: Also) => Promise<void> {
  const { sources, nav, toast } = useShell();
  const alsoUse = useAlso();
  return async (url, token, also) => {
    // Asked beside the sign-in, so that the library doesn't show for a moment first. The sign-in doesn't wait for it.
    const asked = nameToAsk(url, token, top.name === "add-source" && !!top.toOpen);
    const s = await sources.add(url, token);
    toast(`Signed in to ${s.name}`);
    alsoUse(s, also);
    if (top.name === "add-source" || top.name === "welcome") nav({ type: "pop" });
    // From the first-run Welcome (maybe shown over Settings after the last source was removed): the library.
    else nav({ type: "reset", screen: { name: "library" } });
    void inTime(asked).then((name) => {
      // Signed out or removed meanwhile, the source has no screen to show.
      if (name && sources.isSignedIn(s.id)) nav({ type: "offer", screen: { name: "your-name", source: s.id, ...name } });
    });
  };
}
