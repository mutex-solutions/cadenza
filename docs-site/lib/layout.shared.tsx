import type { BaseLayoutProps } from "fumadocs-ui/layouts/shared";
import { repoUrl } from "./shared";

/** Pages that stay in the repository, linked from the sidebar's footer. */
const repoLinks: [string, string][] = [
  ["Release notes", "docs/release-notes/v0.2.md"],
  ["Roadmap", "ROADMAP.md"],
  ["Contributing", "CONTRIBUTING.md"],
  ["Architecture", "ARCHITECTURE.md"],
  ["Security policy", "SECURITY.md"],
  ["Privacy", "PRIVACY.md"],
];

export function baseOptions(): BaseLayoutProps {
  return { nav: { title: "Cadenza", url: "/" }, githubUrl: repoUrl };
}

/** The repository's own pages, under the sidebar: a server component, no client code. */
export function ProjectLinks() {
  return (
    <nav aria-label="Project" className="flex flex-wrap gap-x-3 gap-y-1 px-2 pb-2 text-xs text-fd-muted-foreground">
      {repoLinks.map(([text, path]) => (
        <a key={path} href={`${repoUrl}/blob/main/${path}`} className="hover:text-fd-foreground">
          {text}
        </a>
      ))}
    </nav>
  );
}
