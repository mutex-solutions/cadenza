import { nativeApplicationVersion, nativeBuildVersion } from "expo-application";
import { requireOptionalNativeModule } from "expo";
import Constants from "expo-constants";

/** The part of expo-updates that says what runs; null in tests. */
const updates = requireOptionalNativeModule<{ updateId?: string; isEmbeddedLaunch?: boolean }>("ExpoUpdates");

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

/**
 * What to put into a bug report, a line each: the version, the commit the running code was built from, and the id of the
 * update that came over the air. The id is the one ota.yml prints and takes to roll back, always in lower case.
 */
export function appDetails(): string {
  const commit: unknown = Constants.expoConfig?.extra?.commit;
  const update = updates?.isEmbeddedLaunch === false ? updates.updateId?.toLowerCase() : undefined;
  return [appVersion(), typeof commit === "string" && `Commit ${commit.slice(0, 10)}`, `Update ${update ?? "none, as installed"}`]
    .filter(Boolean)
    .join("\n");
}
