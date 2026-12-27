import { useEffect, useState } from "react";
import { useServices } from "../../app/services.tsx";

/** Only probe for the owner's trace once the membership check confirms the server can share. */
export function useCanTrace(id: string, loaded: boolean): boolean {
  const { client } = useServices();
  const [can, setCan] = useState(false);
  useEffect(() => {
    if (!loaded) return;
    let live = true;
    client.call("trace", { params: { id }, query: { limit: 1 } }).then(
      () => live && setCan(true),
      () => live && setCan(false),
    );
    return () => {
      live = false;
      setCan(false);
    };
  }, [client, id, loaded]);
  return can;
}
