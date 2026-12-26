import { cleanup, configure } from "@testing-library/react";
import { afterEach, beforeAll } from "vitest";
import { loadKeys } from "../keys.tsx";
import { forgetWords } from "../unsentWords.ts";

// Screens load on demand (lazy chunks); the first load in a busy parallel
// run can take over the default 1 s, so findBy/waitFor wait up to 5 s.
configure({ asyncUtilTimeout: 5000 });

// The key list loads after the first screen; here it is there before any test presses a key.
// Reading its modules takes seconds, more on a busy machine.
beforeAll(loadKeys, 60_000);

afterEach(() => {
  cleanup();
  // The next test is another page, which remembers nothing of what this one wrote.
  forgetWords();
  try {
    localStorage.clear();
    sessionStorage.clear();
    history.replaceState(null, "");
  } catch {
    /* node environment */
  }
});
