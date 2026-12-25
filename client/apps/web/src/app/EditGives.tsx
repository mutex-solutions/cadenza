import { useEffect, useState } from "react";
import { editWords, loadFollowing } from "@cadenza/app-state";
import { useServices } from "./services.tsx";

/** Which copies of an artifact update by themselves. Editing is allowed only once that is known, or known not to be. */
export interface Following {
  lines: string[];
  ready: boolean;
}

/** Asks that for one artifact, and again when a copy changes; none asks nothing. */
export function useFollowing(artifactId: string | undefined): Following {
  const { client, sync } = useServices();
  const [known, setKnown] = useState<{ id: string; lines: string[] }>();
  useEffect(() => {
    if (!artifactId) return undefined;
    let latest = 0;
    const load = () => {
      const mine = ++latest;
      void loadFollowing(client, artifactId).then((lines) => mine === latest && setKnown({ id: artifactId, lines }));
    };
    load();
    const stop = sync.onChange((e) => {
      if (e && !(e.kind === "copy.changed" && e.thread === artifactId)) return;
      setKnown(undefined);
      load();
    });
    return () => {
      latest = -1;
      stop();
    };
  }, [client, sync, artifactId]);
  return known && known.id === artifactId ? { lines: known.lines, ready: true } : { lines: [], ready: false };
}

/** What Allow editing gives, and which copies of the artifact update by themselves. */
export function EditGives({ following }: { following: Following }) {
  return (
    <>
      <small>{editWords.gives}</small>
      {!following.ready && <small>{editWords.checking}</small>}
      {following.lines.map((l) => (
        <small key={l}>
          <b>{l}</b>
        </small>
      ))}
    </>
  );
}
