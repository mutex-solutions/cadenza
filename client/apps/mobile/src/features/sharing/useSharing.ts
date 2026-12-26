/** Who can see the artifact itself, for its Share sheet; nothing on a server that can't open it to others. */
import { useCallback, useEffect, useRef, useState } from "react";
import { watchSharing, type SharingWatch } from "@cadenza/app-state";
import type { ArtifactSharing, ShareLink } from "@cadenza/app-transport/api";
import { errorText, useApp } from "../../context";

export interface Sharing {
  sharing?: ArtifactSharing;
  /** Why it can't be read now; what was read before stays. */
  error: string;
  reload: () => void;
  putPerson: SharingWatch["putPerson"];
  put: (link: ShareLink) => void;
}

export function useSharing(id: string, on: boolean): Sharing {
  const { client, sync } = useApp();
  const [sharing, setSharing] = useState<ArtifactSharing>();
  const [error, setError] = useState("");
  const watch = useRef<SharingWatch>(undefined);
  useEffect(() => {
    if (!on) return;
    const current = watchSharing(
      { client, id, onChange: sync.onChange },
      {
        loaded: (s) => {
          setSharing(s);
          setError("");
        },
        failed: (e) => setError(errorText(e)),
      },
    );
    watch.current = current;
    return current.stop;
  }, [client, id, on, sync]);
  return {
    sharing: on ? sharing : undefined,
    error,
    reload: useCallback(() => void watch.current?.reload(), []),
    putPerson: (key, now) => watch.current?.putPerson(key, now),
    put: useCallback((link) => watch.current?.put(link), []),
  };
}
