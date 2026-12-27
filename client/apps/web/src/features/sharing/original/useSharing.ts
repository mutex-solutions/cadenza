/** Who can see an artifact, read and followed while Share is open; asked only of a server that names sharing. */
import { useEffect, useRef, useState } from "react";
import { askServerHas, watchSharing, type SharingWatch } from "@cadenza/app-state";
import type { ArtifactSharing } from "@cadenza/app-transport/api";
import { useServices } from "../../../app/services.tsx";

type Changes = Pick<SharingWatch, "put" | "dropLink" | "putPerson" | "dropPerson">;

/** With what shows a change as it was answered, before all is read again. */
export interface Sharing extends Changes {
  /** Undefined until it answered; null on a server that can't share the artifact itself. */
  data: ArtifactSharing | null | undefined;
  /** Why it could not be read, or not again. */
  error: unknown;
  reload: () => void;
}

export function useSharing(id: string) {
  const { client, sync } = useServices();
  const [data, setData] = useState<ArtifactSharing | null>();
  const [error, setError] = useState<unknown>(null);
  const watch = useRef<SharingWatch>(undefined);
  const start = useRef<() => void>(undefined);
  const first = useRef<Promise<ArtifactSharing | undefined>>(undefined);
  useEffect(() => {
    let answer!: (data?: ArtifactSharing) => void;
    first.current = new Promise((done) => {
      answer = done;
    });
    let live = true;
    const begin = async () => {
      try {
        const can = await askServerHas(client, "share");
        if (!live || watch.current) return;
        if (!can) {
          answer();
          return setData(null);
        }
      } catch (e) {
        answer();
        return void (live && setError(e));
      }
      watch.current = watchSharing(
        { client, id, onChange: sync.onChange },
        {
          loaded: (now) => {
            answer(now);
            setData(now);
            setError(null);
          },
          failed: (error) => {
            answer();
            setError(error);
          },
        },
      );
    };
    start.current = () => void begin();
    start.current();
    return () => {
      live = false;
      answer();
      watch.current?.stop();
      watch.current = undefined;
    };
  }, [client, id, sync]);
  const [does] = useState<Changes & Pick<Sharing, "reload">>(() => ({
    reload: () => (watch.current ? void watch.current.reload() : start.current?.()),
    put: (link) => watch.current?.put(link),
    dropLink: (link) => watch.current?.dropLink(link),
    putPerson: (key, now) => watch.current?.putPerson(key, now),
    dropPerson: (key) => watch.current?.dropPerson(key),
  }));
  return { data, error, first, ...does };
}
