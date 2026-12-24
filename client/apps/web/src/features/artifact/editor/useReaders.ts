import { useCallback, useEffect, useRef, useState } from "react";
import { watchReaders, type ReadersWatch } from "@cadenza/app-state";
import { useServices } from "../../../app/services.tsx";

/** How many agent sessions can read the canvas once it's published, kept current while access changes; confirm asks again before publishing. */
export function useReaders(artifactId?: string): { readers?: number; confirm: () => Promise<void> } {
  const { client, sync } = useServices();
  const [readers, setReaders] = useState<number>();
  const watch = useRef<ReadersWatch>(undefined);
  useEffect(() => {
    const w = watchReaders({ client, onChange: sync.onChange, artifactId }, setReaders);
    watch.current = w;
    return w.stop;
  }, [client, sync, artifactId]);
  const confirm = useCallback(async () => watch.current?.confirm(), []);
  return { readers, confirm };
}
