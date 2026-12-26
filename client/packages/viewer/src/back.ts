/** Lets the browser's Back close what is open over the page, one after the other, instead of leaving the page. */

const MARK = "czOver";
/** How many things were open over the page at this step of the history. */
const level = (): number => Number((history.state as Record<string, unknown> | null)?.[MARK]) || 0;

/** What is open, the topmost last. */
const open: { close: () => void }[] = [];
let going = false;
let waiting: (() => void)[] = [];

/** Goes back over steps whose window is closed: they would do nothing. One at a time, as browsers drop a second one. */
function settle(): void {
  if (going) return;
  if (level() > open.length) {
    going = true;
    history.back();
    return;
  }
  const done = waiting;
  waiting = [];
  for (const f of done) f();
}

function onPop(): void {
  going = false;
  while (open.length > level()) open.pop()?.close();
  settle();
}

window.addEventListener("popstate", onPop);
// A reload keeps the steps of what was open, not the windows.
settle();

/** Adds a step that Back undoes by calling close. Gives what to call when it closed another way; done once the step is gone. */
export function backCloses(close: () => void): () => Promise<void> {
  const it = { close };
  open.push(it);
  history.pushState({ ...(history.state as object | null), [MARK]: open.length }, "", location.href);
  return () => {
    const at = open.indexOf(it);
    if (at < 0) return Promise.resolve();
    open.splice(at, 1);
    // Another screen may have opened meanwhile: its step has no mark and stays.
    return new Promise((resolve) => {
      waiting.push(resolve);
      settle();
    });
  };
}
