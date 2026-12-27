/** Retry a missed setting on resync, but stop on a confirmed level or an older server. Never replay a change. */
import { useEffect, useState } from "react";
import { ApiError, type Client, type SyncEngine } from "@cadenza/app-transport";

interface Answer {
  client: Client;
  level?: string;
  failed?: boolean;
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
        set({ client, level: settings?.level });
      } catch (error) {
        if (mine !== request) return;
        const missing = error instanceof ApiError && error.status === 404;
        set({ client, failed: !missing });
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
    unsupported: !!current && !current.level && !current.failed,
    setLevel: (level: string) => client && set({ client, level }),
  };
}
