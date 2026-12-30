import { sourceWords } from "@cadenza/app-state";
import { useCallback } from "react";
import { useShell } from "../../app/shell";
import { moveToSource, type MoveTo } from "../../lib/notes/move";
import { PHONE } from "../../lib/notes/store";
import { notes } from "./notes";
import { sourceLink } from "./sourceLink";

/**
 * Moves a note of this phone only to a source, from its page or its row, and gives what to say about it. `settle`
 * writes what is typed and not in the file yet. While it runs, the note counts as busy: its row deletes nothing.
 */
export function useMoveNote() {
  const { conns, list } = useShell().sources;
  return useCallback(
    async (key: string, to: MoveTo, settle: () => Promise<void> = async () => undefined): Promise<string> => {
      const nameOf = (place: string) => {
        const s = conns[place]?.source;
        return s ? sourceWords(list, s) : "the source";
      };
      // Who is signed in to each source as Move is pressed: whoever signs in while it waits is somebody else.
      const still = new Map(Object.keys(conns).map((id) => [id, notes.of(id).samePerson()]));
      const from = notes.of(PHONE);
      let left: string | undefined;
      await from.request(key, async () => {
        left = await moveToSource(key, to, {
          from,
          at: (place) => notes.of(place),
          settle,
          nameOf,
          link(at, state) {
            const conn = conns[at.place];
            const same = still.get(at.place);
            if (!conn || !same) return undefined;
            const source = { id: at.place, name: nameOf(at.place), client: conn.client };
            return sourceLink(source, state ? { state } : { onlyYou: at.onlyYou }, same);
          },
        });
      });
      return left ?? `Moved to ${nameOf(to.place)}.`;
    },
    [conns, list],
  );
}
