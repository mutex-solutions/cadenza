// Tells when an element first comes onto the screen. One observer watches every card of the catalog.
import { useEffect, useRef, useState, type RefObject } from "react";

const waiting = new Map<Element, () => void>();
let watch: IntersectionObserver | undefined;

function observer(): IntersectionObserver {
  watch ??= new IntersectionObserver((entries) => {
    for (const { target, isIntersecting } of entries) if (isIntersecting) waiting.get(target)?.();
  });
  return watch;
}

export function useSeen(): [RefObject<HTMLDivElement | null>, boolean] {
  const box = useRef<HTMLDivElement>(null);
  const [seen, see] = useState(typeof IntersectionObserver !== "function");
  useEffect(() => {
    const el = box.current;
    if (seen || !el) return;
    const io = observer();
    waiting.set(el, () => see(true));
    io.observe(el);
    return () => {
      waiting.delete(el);
      io.unobserve(el);
    };
  }, [seen]);
  return [box, seen];
}
