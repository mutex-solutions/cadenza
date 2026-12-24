import { cleanup, configure } from "@testing-library/react";
import { afterEach, beforeAll } from "vitest";
import { loadKeys } from "../keys.tsx";

// Screens load on demand (lazy chunks); the first load in a busy parallel
// run can take over the default 1 s, so findBy/waitFor wait up to 5 s.
configure({ asyncUtilTimeout: 5000 });

// The key list loads after the first screen; here it is there before any test presses a key.
beforeAll(loadKeys);

afterEach(() => {
  cleanup();
  try {
    localStorage.clear();
    sessionStorage.clear();
  } catch {
    /* node environment */
  }
});
