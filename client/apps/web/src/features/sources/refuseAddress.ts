// Which addresses can't be added as another source of this web app.
import { isHostedAddress, type Source } from "@cadenza/app-state";
import { allowedUrl } from "./sourceModel.ts";

/** Why a server can't be added, or undefined when it can. home are the ids this server goes by. */
export function refuseAddress({ id, url }: Pick<Source, "id" | "url">, home: string[], hostedOff: boolean): string | undefined {
  if (home.includes(id)) return "That's this server.";
  if (hostedOff && isHostedAddress(url)) return "This server has Cadenza Hosted turned off.";
  if (new URL(url).pathname !== "/") return "Enter the server address without a path.";
  return allowedUrl(url, home) ? undefined : "Use an https:// address for this server.";
}
