import { DocsBody, DocsDescription, DocsPage, DocsTitle, EditOnGitHub } from "fumadocs-ui/layouts/docs/page";
import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { getMDXComponents } from "@/components/mdx";
import { relativeLink } from "@/components/relative-link";
import { absoluteUrl, ogImagePath, repoUrl, siteUrl } from "@/lib/shared";
import { source } from "@/lib/source";

interface Props {
  params: Promise<{ slug?: string[] }>;
}

export default async function Page(props: Props) {
  const { slug } = await props.params;
  const page = source.getPage(slug);
  if (!page) notFound();
  const MDX = page.data.body;
  return (
    <DocsPage toc={page.data.toc} full={page.data.full}>
      <DocsTitle>{page.data.title}</DocsTitle>
      <DocsDescription>{page.data.description}</DocsDescription>
      <DocsBody>
        <MDX components={getMDXComponents({ a: relativeLink(page) })} />
      </DocsBody>
      <EditOnGitHub href={`${repoUrl}/blob/main/docs/${page.path}`} />
    </DocsPage>
  );
}

export function generateStaticParams() {
  return source.generateParams();
}

export async function generateMetadata(props: Props): Promise<Metadata> {
  const { slug } = await props.params;
  const page = source.getPage(slug);
  if (!page) notFound();
  // Absolute, so it never meets metadataBase's path (which already ends in the base path).
  const image = `${siteUrl}/og/${ogImagePath(page.slugs).join("/")}`;
  return {
    title: page.data.title,
    description: page.data.description,
    alternates: { canonical: absoluteUrl(page.url) },
    openGraph: { title: page.data.title, description: page.data.description, url: absoluteUrl(page.url), images: image },
    twitter: { card: "summary_large_image", images: image },
    other: { "source-of-truth": `${repoUrl}/blob/main/docs/${page.path}` },
  };
}
