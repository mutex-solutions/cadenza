# @cadenza/app-state

What the Cadenza web and phone apps share beyond talking to the server: the
stores that hold the library, sources and settings, and the plain rules both
apps follow (filters and grouping, what a library row says, links, sign-in,
device approval). Plain TypeScript with unit tests, no DOM and no React, so
both apps render the same answers.

```ts
import { LibraryStore, NO_FILTERS } from "@cadenza/app-state";

const library = new LibraryStore({ client });
library.subscribe((state) => render(state));
library.setFilters(NO_FILTERS);
```
