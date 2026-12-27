import { useCallback, useState, useSyncExternalStore } from "react";
import type { AttachedFile, AttachPlace } from "@cadenza/app-state";
import type { FileRef } from "@cadenza/app-transport/api";
import { useWhenBack } from "../../../app/useWhenBack";
import { errorText, useApp } from "../../../context";
import { unsent } from "../../../lib/unsent";
import { pickFiles } from "../../../native/files";
import { pickToAttach } from "../../../native/photos";
import { asPicked, attachingOf } from "./attaching";

export type AttachFrom = "camera" | "library" | "files";

export interface Attached {
  files: AttachedFile[];
  /** Files still go up: nothing is sent before they are there. */
  goingUp: boolean;
  /** Why the last ones picked were not added. */
  refused: string[];
  /** Opens the camera or a picker; resolves once it is closed. The first takes the place of the lost file with the id instead. */
  pick: (from: AttachFrom, instead?: string) => Promise<void>;
  retry: (id: string) => void;
  remove: (id: string) => void;
  /** Where a file is on the phone. */
  uriOf: (id: string) => string | undefined;
  /** Waits until all of them are up and returns them; fails when one can't go. */
  settle: () => Promise<FileRef[]>;
  /** The words wait in the queue, and their files with them: they may have to come up again before they are sent. */
  queued: () => void;
  /** The words with these files went. */
  sent: () => void;
}

const NOWHERE: AttachPlace = { read: () => undefined, keep: () => undefined };

/** The files attached to the words of a place; nothing without one. The place stays the same object while it is about the same words. onRemove: what went wrong with a file goes with it. */
export function useAttached(place: AttachPlace = NOWHERE, onRemove?: () => void): Attached {
  const { client, sourceId } = useApp();
  const all = attachingOf(client, sourceId);
  const subscribe = useCallback(
    (f: () => void) => {
      const stops = [all.subscribe(f), unsent.subscribe(f)];
      return () => stops.forEach((stop) => stop());
    },
    [all],
  );
  useSyncExternalStore(subscribe, () => `${all.version} ${place.read() ?? ""}`);
  const [said, setSaid] = useState<{ place: AttachPlace; refused: string[] }>();
  const files = all.list(place);
  useWhenBack(all.back);
  const say = (refused: string[]) => setSaid({ place, refused });
  return {
    files,
    goingUp: files.some((f) => f.state === "up"),
    refused: said?.place === place ? said.refused : [],
    async pick(from, instead) {
      say([]);
      try {
        const picked = await (from === "files" ? pickFiles() : pickToAttach(from));
        say(all.add(place, picked.map(asPicked), instead));
      } catch (e) {
        say([errorText(e)]);
      }
    },
    retry: (id) => all.retry(place, id),
    remove: (id) => {
      say([]);
      all.remove(place, id);
      onRemove?.();
    },
    uriOf: (id) => all.sourceOf(id)?.uri,
    settle: () => all.settle(place),
    queued: () => say([]),
    sent: () => {
      say([]);
      all.sent(place, files);
    },
  };
}
