import { DocsLayout } from "fumadocs-ui/layouts/docs";
import type { ReactNode } from "react";
import { baseOptions, ProjectLinks } from "@/lib/layout.shared";
import { source } from "@/lib/source";

export default function Layout({ children }: { children: ReactNode }) {
  return (
    <DocsLayout tree={source.getPageTree()} sidebar={{ footer: <ProjectLinks /> }} {...baseOptions()}>
      {children}
    </DocsLayout>
  );
}
