// Expo config plugin: open a tapped notification after Android stopped the app in the background. Android then
// keeps the task, starts a new activity and hands the tap over as a new intent before React has loaded, and
// Expo drops intents that arrive that early. The activity passes such a tap to expo-notifications itself.
// "Before React has loaded" here is not the test Expo makes, so one tap can be handed over twice: the app opens
// a tap once by its identifier (onNotificationTap in src/native/notifications.ts), and this relies on that.
const { withMainActivity } = require("expo/config-plugins");

const MARK = "// cadenza: notification tap";

const ON_NEW_INTENT = `
  ${MARK}
  // A tap that arrives before React has loaded never reaches Expo's listeners: hand it over here.
  override fun onNewIntent(intent: Intent) {
    super.onNewIntent(intent)
    val extras = intent.extras ?: return
    if (extras.containsKey("google.message_id") && reactHost?.currentReactContext == null) {
      NotificationManager.onNotificationResponseFromExtras(extras)
    }
  }
`;

const IMPORTS = ["android.content.Intent", "expo.modules.notifications.notifications.NotificationManager"];

/** setNotificationTap adds onNewIntent to MainActivity.kt. */
function setNotificationTap(source) {
  if (source.includes(MARK)) return source;
  if (/fun onNewIntent\(/.test(source)) throw new Error("MainActivity already has onNewIntent");
  const pkg = /^package [^\n]+\n/m;
  const end = source.lastIndexOf("}");
  if (!pkg.test(source) || end < 0) throw new Error("MainActivity.kt is not a Kotlin class file");
  const out = source.slice(0, end) + ON_NEW_INTENT + source.slice(end);
  return out.replace(pkg, (m) => `${m}\n${IMPORTS.map((name) => `import ${name}`).join("\n")}\n`);
}

module.exports = (config) =>
  withMainActivity(config, (c) => {
    if (c.modResults.language !== "kt") throw new Error("MainActivity is not Kotlin");
    c.modResults.contents = setNotificationTap(c.modResults.contents);
    return c;
  });
module.exports.setNotificationTap = setNotificationTap;
