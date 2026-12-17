# Cadenza docs

The user docs moved to **https://mutex.solutions/docs/cadenza/** (the company site builds them from its own repository).

What stays here:

- [reference/](reference/): the reference generated from the code by `cadenza-gen` (`make gen`): the
  [CLI](reference/cli.md), [MCP tools](reference/mcp-tools.md), [HTTP API](reference/api.md),
  [configuration](reference/configuration.md), [errors](reference/errors.md), [templates](reference/templates.md) and
  the [agent guide](reference/agent-guide.md), with [reference.json](reference/reference.json) for checking the site's
  pages against the code. [cadenza.md](cadenza.md) is the agent guide as the CLI prints its path.
- [maintainers/](maintainers/): release, store and benchmark setup for contributors.
- [hosted/](hosted/): the hosted service's runbook and legal pages; [release-notes/](release-notes/).
- Stubs at the old page paths, which released binaries and older links print.
