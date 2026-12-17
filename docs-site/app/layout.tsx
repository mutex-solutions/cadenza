import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Provider } from "@/components/provider";
import { appName, siteUrl } from "@/lib/shared";
import "./global.css";

export const metadata: Metadata = {
  metadataBase: new URL(`${siteUrl}/`),
  title: { template: `%s | ${appName}`, default: appName },
  description: "Cadenza shows you what your coding agents made and lets you answer their questions from any device.",
  openGraph: { siteName: appName, type: "website" },
};

export default function Layout({ children }: { children: ReactNode }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body className="flex flex-col min-h-screen">
        <Provider>{children}</Provider>
      </body>
    </html>
  );
}
