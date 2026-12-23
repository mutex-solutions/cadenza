import { useEffect, useState } from "react";
import { canvasReaders } from "@cadenza/app-state";
import { useServices } from "../../../app/services.tsx";

/** How many agent sessions can read the canvas once it's published, when the server says; kept current while access changes. */
export function useReaders(artifactId?: string): number | undefined {
  const { client, onChange } = useServices();
  const [readers, setReaders] = useState<number>();
  useEffect(() => {
    let current = true;
    const load = () => void canvasReaders(client, artifactId).then((n) => current && setReaders(n));
    load();
    const stop = onChange((e) => {
      if (e.kind.startsWith("access.") || e.kind === "machine.changed") load();
    });
    return () => {
      current = false;
      stop();
    };
  }, [client, onChange, artifactId]);
  return readers;
}
