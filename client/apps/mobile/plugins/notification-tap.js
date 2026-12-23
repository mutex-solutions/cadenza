// Expo config plugin: open a tapped notification after Android stopped the app in the background. Android then
// keeps the task, starts a new activity and hands the tap over as a new intent before React has loaded, and
// Expo drops intents that arrive that early. The activity passes such a tap to expo-notifications itself.
// "Before React has loaded" here is not the test Expo makes, so one tap can be handed over twice: the app opens
// a tap once by its identifier (onNotificationTap in src/native/notifications.ts), and this relies on that.
// Android also gives that new activity the intent that first started the task. When that was an older tap, Expo
// would open it again, from the app icon too, and drop the new tap (it keeps only the first one that waits for
// React). The activity takes the older tap's message id away first, so Expo no longer reads it as a tap.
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

const SUPER_ON_CREATE = /^( *)super\.onCreate\(/m;

const DROP_OLD_TAP = `// A restored activity, or one opened from Recents, still carries the tap that first started it: not a new tap.
if (savedInstanceState != null || (intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) {
  intent.removeExtra("google.message_id")
}`;

const IMPORTS = ["android.content.Intent", "expo.modules.notifications.notifications.NotificationManager"];

/** setNotificationTap adds onNewIntent to MainActivity.kt, and drops an old tap at the start of its onCreate. */
function setNotificationTap(source) {
  if (source.includes(MARK)) return source;
  if (/fun onNewIntent\(/.test(source)) throw new Error("MainActivity already has onNewIntent");
  const pkg = /^package [^\n]+\n/m;
  const end = source.lastIndexOf("}");
  if (!pkg.test(source) || end < 0) throw new Error("MainActivity.kt is not a Kotlin class file");
  if (!SUPER_ON_CREATE.test(source) || !source.includes("onCreate(savedInstanceState: Bundle?)"))
    throw new Error("MainActivity has no onCreate(savedInstanceState) to change");
  const out = (source.slice(0, end) + ON_NEW_INTENT + source.slice(end)).replace(
    SUPER_ON_CREATE,
    (call, indent) => `${DROP_OLD_TAP.replace(/^/gm, indent)}\n${call}`,
  );
  return out.replace(pkg, (m) => `${m}\n${IMPORTS.map((name) => `import ${name}`).join("\n")}\n`);
}

module.exports = (config) =>
  withMainActivity(config, (c) => {
    if (c.modResults.language !== "kt") throw new Error("MainActivity is not Kotlin");
    c.modResults.contents = setNotificationTap(c.modResults.contents);
    return c;
  });
module.exports.setNotificationTap = setNotificationTap;
