import { cleanup, configure } from "@testing-library/react";
import { afterEach } from "vitest";

// Screens load on demand (lazy chunks); the first load in a busy parallel
// run can take over the default 1 s, so findBy/waitFor wait up to 5 s.
configure({ asyncUtilTimeout: 5000 });

afterEach(() => {
  cleanup();
  try {
    localStorage.clear();
  } catch {
    /* node environment */
  }
});
