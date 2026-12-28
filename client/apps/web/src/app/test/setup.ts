import { cleanup, configure } from "@testing-library/react";
import { afterEach, beforeAll } from "vitest";
import { forgetFirstScreen } from "../firstScreen.ts";
import { loadKeys } from "../keys.tsx";
// Here from the start, as in a browser that has other servers; sources.late.test.ts is about before it has loaded.
import "../../features/sources/registry.ts";
import { addLaterCalls } from "../laterCalls.ts";
import { navigate } from "../router.tsx";
import { forgetWords } from "../unsentWords.ts";

// Screens load on demand (lazy chunks); the first load in a busy parallel
// run can take over the default 1 s, so findBy/waitFor wait up to 5 s.
configure({ asyncUtilTimeout: 5000 });

// Every call is known here, as in a page that has loaded a later file; test/first-load.test.mjs is about the first load.
addLaterCalls();

// The key list loads after the first screen; here it is there before any test presses a key.
// Reading its modules takes seconds, more on a busy machine.
beforeAll(loadKeys, 60_000);

afterEach(() => {
  cleanup();
  // The next test is another page, which remembers nothing of what this one wrote.
  forgetWords();
  forgetFirstScreen();
  try {
    localStorage.clear();
    sessionStorage.clear();
    // Also not that it was reached with Back: that lets a search in the address win over the one in the library.
    navigate("/?next", { replace: true });
    history.replaceState(null, "", "/");
    // The settings read once are read again, as when another tab clears the storage: none stays as a test set it.
    window.dispatchEvent(new StorageEvent("storage", { key: null }));
  } catch {
    /* node environment */
  }
});
