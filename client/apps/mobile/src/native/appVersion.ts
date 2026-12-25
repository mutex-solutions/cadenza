import { nativeApplicationVersion, nativeBuildVersion } from "expo-application";
import Constants from "expo-constants";

/** The release this app runs: the one that came over the air, or the installed build's; null when unknown. */
export function runningVersion(): string | null {
  return Constants.expoConfig?.version ?? nativeApplicationVersion;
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
