import { useEffect, useState } from "react";
import { serverHas } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { useServices } from "../../app/services.tsx";

/** The server answers its trace to an artifact's owner only; one that doesn't name sharing isn't asked. */
async function answersTrace(client: Client, id: string): Promise<boolean> {
  if (!(await serverHas(client, "share"))) return false;
  return client.call("trace", { params: { id }, query: { limit: 1 } }).then(
    () => true,
    () => false,
  );
}

/** Whether the trace of this artifact is there for you, asked once the artifact shows. */
export function useCanTrace(id: string, loaded: boolean): boolean {
  const { client } = useServices();
  const [can, setCan] = useState(false);
  useEffect(() => {
    if (!loaded) return;
    let live = true;
    void answersTrace(client, id).then((yes) => live && setCan(yes));
    return () => {
      live = false;
      setCan(false);
    };
  }, [client, id, loaded]);
  return can;
}
