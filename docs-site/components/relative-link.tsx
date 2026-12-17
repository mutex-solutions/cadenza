import defaultMdxComponents from "fumadocs-ui/mdx";
import { posix } from "node:path";
import type { ComponentProps } from "react";
import { repoUrl } from "@/lib/shared";
import { source } from "@/lib/source";

type Page = NonNullable<ReturnType<typeof source.getPage>>;
const Link = defaultMdxComponents.a;

/**
 * Links in the Markdown are relative `.md` paths, so they work on GitHub too.
 * On the site, one to another site page becomes that page's address; one to
 * a page the site leaves out (maintainer notes, the hosted runbook) opens it
 * on GitHub.
 */
export function relativeLink(page: Page) {
  return function RelativeLink({ href, ...props }: ComponentProps<"a">) {
    return <Link href={href ? resolve(href, page) : href} {...props} />;
  };
}

function resolve(href: string, page: Page): string {
  if (/^[a-z][a-z0-9+.-]*:/i.test(href) || href.startsWith("/") || href.startsWith("#")) return href;
  const relative = href.startsWith(".") ? href : `./${href}`;
  const resolved = source.resolveHref(relative, page);
  if (resolved !== relative) return resolved;
  return `${repoUrl}/blob/main/${posix.join("docs", posix.dirname(page.path), href)}`;
}
