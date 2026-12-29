// Run inside Chromium: start at navigation or the input event, not at Playwright's actionability checks.
export function measureRender({ name, selector }: { name: string; selector: string }) {
  function start(time: number) {
    function check() {
      const target = document.querySelector<HTMLElement>(selector);
      const filtering = name === "search" && document.querySelectorAll(".lrow").length !== 1;
      if (!target?.offsetHeight || filtering) return requestAnimationFrame(check);
      // Let the browser paint the frame containing the result before stopping the clock.
      requestAnimationFrame(() => performance.measure(name, { start: time }));
    }
    requestAnimationFrame(check);
  }
  if (name === "library") {
    if (location.pathname === "/") start(0);
    return;
  }
  const event = name === "search" ? "input" : "click";
  window.addEventListener(event, (e) => start(e.timeStamp), { capture: true, once: true });
}

/** Run inside Chromium: nothing has come from the server for a while, and the browser has nothing left to do. */
export function atRest() {
  const last = Math.max(0, ...performance.getEntriesByType("resource").map((r) => (r as PerformanceResourceTiming).responseEnd));
  if (document.readyState !== "complete" || performance.now() - last < 250) return false;
  return new Promise<boolean>((done) => requestIdleCallback(() => done(true), { timeout: 1000 }));
}

export function percentiles(samples: number[]) {
  const sorted = samples.toSorted((a, b) => a - b);
  const rank = (p: number) => sorted[Math.ceil(sorted.length * p) - 1]!;
  return { p50: rank(0.5), p95: rank(0.95), p99: rank(0.99) };
}
