/** Hears when a row link is pressed and holds what is on screen still until the click is over (still.ts). */
import { setPressed } from "./still.ts";

let timer: ReturnType<typeof setTimeout> | undefined;
const heard = ({ type, target }: Event) => {
  clearTimeout(timer);
  // Other controls, such as Show, need to see the new rows as soon as they change the list.
  if (type === "pointerdown") setPressed(target instanceof Element && !!target.closest("a.row"));
  // Everything that listens for the click has it first. After a touch it comes a moment after the release, or not at all.
  else timer = setTimeout(() => setPressed(false), type === "pointerup" ? 300 : 0);
};
for (const type of ["pointerdown", "pointerup", "click", "pointercancel", "contextmenu", "dragstart"])
  globalThis.addEventListener?.(type, heard, true);
