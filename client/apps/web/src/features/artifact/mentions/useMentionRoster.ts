/** Some servers have mentions before they advertise sharing. Don't enable the rest of Share on their behalf. */
import { useEffect, useRef, useState } from "react";
import { watchSharing } from "@cadenza/app-state";
import type { ArtifactSharing } from "@cadenza/app-transport/api";
import { useServices } from "../../../app/services.tsx";
import { useMentionLevel } from "../../sharing/index.ts";

export function useMentionRoster(id: string, needed: boolean) {
  const { client, onChange } = useServices();
  const [level] = useMentionLevel(needed);
  const [data, setData] = useState<ArtifactSharing>();
  const watch = useRef<ReturnType<typeof watchSharing>>(undefined);
  useEffect(() => {
    if (!needed || !level) return;
    const current = watchSharing({ client, id, onChange }, { loaded: setData, failed: () => setData(undefined) });
    watch.current = current;
    return () => {
      current.stop();
      watch.current = undefined;
    };
  }, [needed, level, client, id, onChange]);
  return { data, refresh: () => void watch.current?.reload() };
}
