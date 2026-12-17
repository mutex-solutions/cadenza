import { llms, loader } from "fumadocs-core/source";
import { metaSchema, pageSchema } from "fumadocs-core/source/schema";
import { defineDocs } from "fumadocs-mdx/macro";
import { siteUrl } from "./shared";

// The site reads the repository's docs/ in place. Left out: the stubs that
// keep old links working, maintainer notes, the hosted service's runbook and
// legal pages, release notes, and docs/cadenza.md (shown as
// reference/agent-guide.md). scripts/check-links.mjs keeps this list honest.
const docs = defineDocs({
  dir: "../docs",
  docs: {
    files: [
      "**/*.md",
      "!README.md",
      "!cadenza.md",
      "!self-hosting.md",
      "!backups.md",
      "!examples.md",
      "!faq.md",
      "!lan-discovery.md",
      "!library.md",
      "!limits.md",
      "!migrating-to-v0.2.md",
      "!permissions.md",
      "!share-hosts.md",
      "!sso-keycloak.md",
      "!agents/README.md",
      "!maintainers/**",
      "!hosted/**",
      "!release-notes/**",
    ],
    schema: pageSchema,
    postprocess: { includeProcessedMarkdown: true },
  },
  meta: {
    files: ["**/meta.json", "!maintainers/**", "!hosted/**"],
    schema: metaSchema,
  },
});

export const source = loader({
  baseUrl: "/",
  source: docs.toFumadocsSource(),
});

export const docsLlms = llms(source, {
  renderPage: async (page) => `# ${page.data.title} (${siteUrl}${page.url})

${await page.data.getText("processed")}`,
  // Markdown copies of the pages and sections are served under /llms.mdx.
  renderUrl: (item) => (/\.(md|txt)$/.test(item.url) ? `${siteUrl}/llms.mdx${item.url}` : `${siteUrl}${item.url}`),
});
