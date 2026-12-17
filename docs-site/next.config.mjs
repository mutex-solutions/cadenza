import { createMDX } from "fumadocs-mdx/next";

const withMDX = createMDX();
const siteModules = new URL("node_modules", import.meta.url).pathname;
const repoRoot = new URL("..", import.meta.url).pathname;

/** @type {import('next').NextConfig} */
const config = {
  // A static site in out/, copied under /docs/ of the hosted web app's
  // Cloudflare Pages output (deploy/hosted/pages/build.sh).
  output: "export",
  basePath: "/docs",
  // Every page is a folder with index.html, which any static host serves
  // without rewrites.
  trailingSlash: true,
  images: { unoptimized: true },
  reactStrictMode: true,
  outputFileTracingRoot: repoRoot,
  // The Markdown lives in the repository's docs/, outside this folder: the
  // modules compiled from it find their packages here. The build uses
  // webpack (`next build --webpack`) because Turbopack has no such setting.
  webpack: (webpackConfig) => {
    webpackConfig.resolve.modules = [...(webpackConfig.resolve.modules ?? ["node_modules"]), siteModules];
    return webpackConfig;
  },
};

export default withMDX(config);
