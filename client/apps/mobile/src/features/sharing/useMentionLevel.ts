/** Retry a missed setting on resync, but stop on a confirmed level or an older server. Never replay a change. */
import { useEffect, useState } from "react";
import { ApiError, type Client, type SyncEngine } from "@cadenza/app-transport";
import type { MentionPermission } from "@cadenza/app-transport/api";

interface Answer {
  client: Client;
  level?: string;
  allowed?: MentionPermission[];
  failed?: boolean;
  ask?: () => Promise<void>;
}

export function useMentionLevel(client?: Client, sync?: SyncEngine) {
  const [answer, set] = useState<Answer>();
  useEffect(() => {
    if (!client || !sync) return;
    let request = 0;
    const ask = async () => {
      if (request < 0) return;
      const mine = ++request;
      try {
        const settings = await client.call("settings-mentions");
        if (mine !== request) return;
        set({ client, level: settings?.level, allowed: settings?.allowed });
      } catch (error) {
        if (mine !== request) return;
        const missing = error instanceof ApiError && error.status === 404;
        set({ client, failed: !missing, ask });
        if (!missing) return;
      }
      stop();
    };
    const off = sync.onChange((event) => {
      if (!event) void ask();
    });
    const stop = () => {
      request = -1;
      off();
    };
    void ask();
    return stop;
  }, [client, sync]);
  const current = answer?.client === client ? answer : undefined;
  return {
    level: current?.level,
    failed: current?.failed,
    retry: () => void current?.ask?.(),
    unsupported: !!current && !current.level && !current.failed,
    allowed: current?.allowed ?? [],
    setLevel: (level: string) => client && set({ client, level, allowed: level === "off" ? [] : current?.allowed }),
    forget: (id: string) => current && set({ ...current, allowed: current.allowed?.filter((p) => p.id !== id) }),
  };
}
