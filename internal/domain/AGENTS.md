# internal/domain

Entities and rules with no I/O, one package per context, named `<context>domain` (for example
`accessdomain`) so it never collides with the use-case package of the same context.

## Rules here

- Imports only the standard library and `internal/kernel` (depguard rule `domain`). `keydomain` alone may also
  import `internal/pkg/keywire`, for signed requests and their shared limits (rule `keydomain`). No `spec`, no ports,
  no `context.Context`, no storage, no clock other than a `time.Time` passed in.
- Aggregates guard their own rules: constructors validate, fields are unexported where it matters, and
  state changes go through methods that return errors.
- Errors are `kernel` errors with a kind and fix text.
- Tests are pure and table-driven; they run in milliseconds.

## Moving a type here

Move an aggregate from `internal/usecase/<context>` when it has no I/O. Update the use-case package to use
`<context>domain.X`; the behaviour and the tests stay the same, and the tests move with the code.
