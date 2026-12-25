import { nativeApplicationVersion, nativeBuildVersion } from "expo-application";
import Constants from "expo-constants";
import { versionOlder } from "../lib/versionOlder";

/** The release this app runs: the installed build's, or a later one that came over the air; null when unknown. */
export function runningVersion(): string | null {
  const bundle = Constants.expoConfig?.version;
  return bundle && versionOlder(nativeApplicationVersion, bundle) ? bundle : nativeApplicationVersion;
}

/**
 * The version Settings shows: the installed build as the stores and TestFlight name it, "0.3.3 (1000032)", after the
 * release that came over the air, if any: "0.3.5, on 0.3.3 (1000032)".
 */
export function appVersion(): string {
  const version = nativeApplicationVersion ?? "unknown";
  const build = nativeBuildVersion ? `${version} (${nativeBuildVersion})` : version;
  const running = runningVersion();
  return running && running !== nativeApplicationVersion ? `${running}, on ${build}` : build;
}
