import { S } from "@cadenza/strings";
import { copyText } from "../../app/clipboard.ts";
import { artifactPath } from "../../app/router.tsx";
import type { Services } from "../../app/services.tsx";

/** Copies the address that opens an artifact, on this source or the one its list shows, and says so. */
export async function copyRowLink(id: string, { toaster, source }: Pick<Services, "toaster" | "source">): Promise<void> {
  const ok = await copyText((source?.url ?? location.origin) + artifactPath(id));
  toaster.show(ok ? S.toast.linkCopied : S.toast.copyBlocked);
}
