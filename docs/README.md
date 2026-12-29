# Cadenza docs

The user docs are at **https://mutex.solutions/docs/cadenza/** (the company site builds them from its own repository).
The docs [as they were before the move](https://github.com/mutex-solutions/cadenza/tree/b72c3df0cc3c1fced94b26912384d37eef299c06/docs) stay in the history.

What stays here:

- [reference/](reference/): the reference generated from the code by `cadenza-gen` (`make gen`): the
  [CLI](reference/cli.md), [MCP tools](reference/mcp-tools.md), [HTTP API](reference/api.md),
  [configuration](reference/configuration.md), [errors](reference/errors.md), [templates](reference/templates.md) and
  the [agent guide](reference/agent-guide.md), with [reference.json](reference/reference.json) for checking the site's
  pages against the code. [cadenza.md](cadenza.md) is the agent guide as the CLI prints its path.
- [update-check.md](update-check.md): the server's daily update check: what it sends, how to turn it off and what the
  project keeps.
- [templates-and-blocks.md](templates-and-blocks.md): make a page from a form, add a block and review an agent's
  changes to a design.
- [library.md](library.md): archive and restore work on your phone, or turn off an artifact's public pages and
  share links.
- [mentions.md](mentions.md): how an @name in text becomes a mention, and that copies and public pages show names as
  plain text.
- [drawings.md](drawings.md): drawings on the web and the phone, in notes and with two people, and what agents can
  do with `cadenza draw`.
- [maintainers/](maintainers/): release, store and benchmark setup for contributors, and how to
  [trace a server request](maintainers/tracing.md).
- [release-notes/](release-notes/): the longer notes of v0.2. Later releases are in the [changelog](../CHANGELOG.md).
