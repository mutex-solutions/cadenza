import { useEffect, useRef } from "react";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";

/** Calls read when this source has a change whose kind is wanted, and when changes on it may have been missed. */
export function useSourceChanges(wanted: (kind: string) => boolean, read: () => void): void {
  const { sources } = useShell();
  const { sourceId } = useApp();
  const latest = useRef({ wanted, read });
  useEffect(() => {
    latest.current = { wanted, read };
  });
  const { onChange } = sources;
  useEffect(
    () =>
      onChange?.((id, kind) => {
        if (id === sourceId && (!kind || latest.current.wanted(kind))) latest.current.read();
      }),
    [onChange, sourceId],
  );
}
