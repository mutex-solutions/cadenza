// The pictures of a long catalog, two in each frame from the top: opening it and typing in its search stay quick, and
// a finger that scrolls finds them drawn.
import { useEffect, useState } from "react";

const IN_A_FRAME = 2;
const waiting = new Set<() => void>();
let frame: number | undefined;

function next() {
  frame = undefined;
  for (const draw of Array.from(waiting).slice(0, IN_A_FRAME)) {
    waiting.delete(draw);
    draw();
  }
  ask();
}
function ask() {
  if (waiting.size && frame === undefined) frame = requestAnimationFrame(next);
}

/** Whether it is this one's turn to be drawn; it stays drawn from then on. */
export function useTurn(): boolean {
  const [mine, setMine] = useState(false);
  useEffect(() => {
    const draw = () => setMine(true);
    waiting.add(draw);
    ask();
    return () => {
      waiting.delete(draw);
    };
  }, []);
  return mine;
}
