/** An earlier server has no setting. A temporary outage needs another read when the connection returns. */
import { useEffect, useState } from "react";
import type { MentionPermission } from "@cadenza/app-transport/api";
import { ApiError } from "@cadenza/app-transport";
import { useServices } from "../../app/services.tsx";

export function useMentionLevel(needed = true) {
  const { client, onChange } = useServices();
  const [level, setLevel] = useState("");
  const [allowed, setAllowed] = useState<MentionPermission[]>([]);
  useEffect(() => {
    if (!needed) return;
    let latest = 0;
    const read = async () => {
      const mine = ++latest;
      try {
        const result = await client.call("settings-mentions");
        if (mine !== latest) return;
        stop();
        setLevel(result.level);
        setAllowed(result.allowed ?? []);
      } catch (e) {
        if (mine === latest && e instanceof ApiError && e.status === 404) stop();
      }
    };
    const stop = onChange((e) => {
      if (!e) void read();
    });
    void read();
    return () => {
      latest++;
      stop();
    };
  }, [client, needed, onChange]);
  return [level, setLevel, allowed, setAllowed] as const;
}
