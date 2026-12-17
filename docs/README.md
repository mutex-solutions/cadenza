# Cadenza docs

The user docs are moving to **https://mutex.solutions/docs/cadenza/** (the company site builds them from its own repository).
The site isn't live yet: until it is, read the docs
[as they were before the move](https://github.com/mutex-solutions/cadenza/tree/b72c3df0cc3c1fced94b26912384d37eef299c06/docs).

What stays here:

- [reference/](reference/): the reference generated from the code by `cadenza-gen` (`make gen`): the
  [CLI](reference/cli.md), [MCP tools](reference/mcp-tools.md), [HTTP API](reference/api.md),
  [configuration](reference/configuration.md), [errors](reference/errors.md), [templates](reference/templates.md) and
  the [agent guide](reference/agent-guide.md), with [reference.json](reference/reference.json) for checking the site's
  pages against the code. [cadenza.md](cadenza.md) is the agent guide as the CLI prints its path.
- [maintainers/](maintainers/): release, store and benchmark setup for contributors.
- [hosted/](hosted/): the hosted service's runbook and legal pages; [release-notes/](release-notes/).
- Stubs at the old page paths, which released binaries and older links print.
