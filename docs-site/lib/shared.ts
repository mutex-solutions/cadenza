/** Where the site is served: a sub-path of the hosted web app. */
export const basePath = "/docs";
export const siteOrigin = "https://cadenza.mutex.solutions";
export const siteUrl = `${siteOrigin}${basePath}`;
export const appName = "Cadenza docs";
export const repoUrl = "https://github.com/mutex-solutions/cadenza";

/** The absolute address of a page, for canonical links and the sitemap. */
export function absoluteUrl(path: string): string {
  const clean = path === "/" ? "/" : `${path.replace(/\/$/, "")}/`;
  return `${siteUrl}${clean}`;
}

/** The Open Graph image of a page, generated at build time. */
export function ogImagePath(slugs: string[]): string[] {
  return [...slugs, "image.png"];
}
