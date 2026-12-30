/** The app's own keys. What they do loads with the key list, after the first screen (shellKeys.ts). */
import { useLateKeys } from "../keys.tsx";
import { useServices } from "../services.tsx";
import type { ShellScreen } from "./shellKeys.ts";

export function useShellKeys(screen: ShellScreen): void {
  const services = useServices();
  const { toaster, library, recent, client } = services;
  useLateKeys((late) => late.shellKeys({ ...screen, toaster, library, recent, client, star: (row) => late.starRow(services, row) }), true);
}
