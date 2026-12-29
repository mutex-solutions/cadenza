/** What each engine, and Vite for a stylesheet, says of a file it couldn't get. Anything else is the file's own error. */
const NOT_LOADED =
  /dynamically imported module|Importing a module script failed|JavaScript MIME type|Cross-origin script load denied|Unable to preload CSS/;

export const notLoaded = (e: unknown): e is Error => e instanceof Error && NOT_LOADED.test(e.message);
