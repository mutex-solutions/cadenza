/** This app's version and build, as the stores and TestFlight show them: "0.3.1 (1000032)". */
import { nativeApplicationVersion, nativeBuildVersion } from "expo-application";

export function appVersion(): string {
  const version = nativeApplicationVersion ?? "unknown";
  return nativeBuildVersion ? `${version} (${nativeBuildVersion})` : version;
}
