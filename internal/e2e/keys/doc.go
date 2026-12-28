// Package keys has the tests of keys for agents as one whole: the built
// server on SQLite and PostgreSQL, the built key helper and the built command
// for agents, each a process of its own, a browser of the owner with the web
// app's own code in Node, and a made-up registry over HTTPS that real programs
// such as npm read from. All of it runs as the user who runs the tests, on this
// computer alone. The feature is switched off in what people get.
//
// The tests need the client's packages (pnpm install in client/) and Node, and
// skip without them; with CADENZA_E2E_KEYS=1 they fail instead.
// CADENZA_TEST_POSTGRES adds PostgreSQL.
package keys
