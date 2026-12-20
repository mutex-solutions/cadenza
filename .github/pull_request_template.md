## What and why

<!-- One or two sentences. Link the issue if there is one. -->

## Checklist

- [ ] Every new or changed piece of code has tests.
- [ ] `make check` passes (lint and Go tests). It does not run web tests: when you touched `client/`, `cd client && pnpm -r test` also passes.
- [ ] If you changed the spec, database schema, generated types or wiring, `make gen` was run and its output committed (CI checks for stale generated files).
- [ ] User-facing behaviour is documented (the docs site at mutex.solutions/docs/cadenza, or command help).
