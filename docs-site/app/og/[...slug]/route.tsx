import { generateOGImage } from "fumadocs-ui/og";
import { notFound } from "next/navigation";
import { appName, ogImagePath } from "@/lib/shared";
import { source } from "@/lib/source";

export const revalidate = false;

interface Context {
  params: Promise<{ slug: string[] }>;
}

/** The Open Graph image of each page, drawn at build time. */
export async function GET(_req: Request, { params }: Context) {
  const { slug } = await params;
  const page = source.getPage(slug.slice(0, -1));
  if (!page) notFound();
  return generateOGImage({ title: page.data.title, description: page.data.description, site: appName });
}

export function generateStaticParams() {
  return source.getPages().map((page) => ({ slug: ogImagePath(page.slugs) }));
}
