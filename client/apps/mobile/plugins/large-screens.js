// Expo config plugin: keep the app and the user's place across rotation, folding,
// split-screen or desktop resizing and display-size or text-size changes. The activity handles
// these itself (React Native re-lays out from useWindowDimensions); letting Android
// recreate it would reset the app to the inbox.
const { withAndroidManifest, withGradleProperties } = require("expo/config-plugins");

const HANDLED = [
  "keyboard",
  "keyboardHidden",
  "orientation",
  "screenSize",
  "screenLayout",
  "smallestScreenSize",
  "density",
  "fontScale",
  "uiMode",
];

/** setLargeScreen updates the main activity: handled config changes, resizable, no orientation lock. */
function setLargeScreen(manifest) {
  const app = manifest.manifest.application?.[0];
  const main = app?.activity?.find((a) => a.$?.["android:name"] === ".MainActivity");
  if (!main) throw new Error("AndroidManifest.xml has no .MainActivity");
  const have = new Set((main.$["android:configChanges"] ?? "").split("|").filter(Boolean));
  for (const c of HANDLED) have.add(c);
  main.$["android:configChanges"] = [...have].join("|");
  main.$["android:resizeableActivity"] = "true";
  delete main.$["android:screenOrientation"];
  return manifest;
}

/**
 * setLegacyPackaging stores native libraries compressed and unpacks them at install.
 * Loading them straight from the APK crashes at start on x86_64 emulators running
 * the arm64 APK through translation.
 */
function setLegacyPackaging(props) {
  const out = props.filter((p) => !(p.type === "property" && p.key === "expo.useLegacyPackaging"));
  out.push({ type: "property", key: "expo.useLegacyPackaging", value: "true" });
  return out;
}

module.exports = (config) =>
  withGradleProperties(
    withAndroidManifest(config, (c) => {
      c.modResults = setLargeScreen(c.modResults);
      return c;
    }),
    (c) => {
      c.modResults = setLegacyPackaging(c.modResults);
      return c;
    },
  );
module.exports.setLargeScreen = setLargeScreen;
module.exports.setLegacyPackaging = setLegacyPackaging;
