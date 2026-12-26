import { useEffect, useState } from "react";
import type { ShareCopies } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";

/** The copies with a page just made here, which counts before the list has it: a second press must not make another. */
export function useMade(read: ShareCopies, onPut: (copy: SentCopy) => void) {
  const [made, setMade] = useState<SentCopy>();
  const listed = read.copies.some((c) => c.id === made?.id);
  useEffect(() => {
    if (listed) setMade(undefined);
  }, [listed]);
  const data = made && !listed ? { ...read, copies: [made, ...read.copies] } : read;
  const put = (copy: SentCopy) => {
    setMade((m) => (m?.id === copy.id ? copy : m));
    onPut(copy);
  };
  return { data, put, setMade };
}
