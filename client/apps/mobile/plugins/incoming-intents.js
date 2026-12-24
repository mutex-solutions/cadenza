// Expo config plugin: what opens the app from outside (a tapped notification, a link, a share) arrives once, also
// after Android stopped the app in the background. Android then keeps the task, starts a new activity and hands the
// new intent over before React has loaded, and Expo drops intents that arrive that early. The activity passes such a
// tap to expo-notifications and such a link to expo-linking itself, and every share to modules/cadenza-share.
// "Before React has loaded" here is not the test Expo makes, so one tap can be handed over twice: the app opens
// a tap once by its identifier (onNotificationTap in src/native/notifications.ts), and this relies on that. A link
// handed over twice is only stored twice.
// Android also gives that new activity the intent that first started the task. Expo would open that old tap or link
// again, from the app icon too. The activity puts an empty intent in its place first.
const { withMainActivity } = require("expo/config-plugins");

const MARK = "// cadenza: incoming intents";

const ON_NEW_INTENT = `
  ${MARK}
  // What arrives before React has loaded never reaches Expo's listeners: hand it over here.
  override fun onNewIntent(intent: Intent) {
    super.onNewIntent(intent)
    SharedIntents.offer(intent)
    if (reactHost?.currentReactContext != null) return
    if (intent.action == Intent.ACTION_VIEW && intent.data != null) ExpoLinkingModule.initialURL = intent.data
    val extras = intent.extras ?: return
    if (extras.containsKey("google.message_id")) {
      NotificationManager.onNotificationResponseFromExtras(extras)
    }
  }
`;

const SUPER_ON_CREATE = /^( *)super\.onCreate\(/m;

const DROP_OLD_INTENT = `// A restored activity, or one opened from Recents, still carries what first started it: nothing new.
if (savedInstanceState != null || (intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) {
  intent = Intent(this, MainActivity::class.java)
}
SharedIntents.offer(intent)`;

const IMPORTS = [
  "android.content.Intent",
  "dev.cadenza.share.SharedIntents",
  "expo.modules.linking.ExpoLinkingModule",
  "expo.modules.notifications.notifications.NotificationManager",
];

/** setIncomingIntents adds onNewIntent to MainActivity.kt, and drops an old intent at the start of its onCreate. */
function setIncomingIntents(source) {
  if (source.includes(MARK)) return source;
  if (/fun onNewIntent\(/.test(source)) throw new Error("MainActivity already has onNewIntent");
  const pkg = /^package [^\n]+\n/m;
  const end = source.lastIndexOf("}");
  if (!pkg.test(source) || end < 0) throw new Error("MainActivity.kt is not a Kotlin class file");
  if (!SUPER_ON_CREATE.test(source) || !source.includes("onCreate(savedInstanceState: Bundle?)"))
    throw new Error("MainActivity has no onCreate(savedInstanceState) to change");
  const out = (source.slice(0, end) + ON_NEW_INTENT + source.slice(end)).replace(
    SUPER_ON_CREATE,
    (call, indent) => `${DROP_OLD_INTENT.replace(/^/gm, indent)}\n${call}`,
  );
  return out.replace(pkg, (m) => `${m}\n${IMPORTS.map((name) => `import ${name}`).join("\n")}\n`);
}

module.exports = (config) =>
  withMainActivity(config, (c) => {
    if (c.modResults.language !== "kt") throw new Error("MainActivity is not Kotlin");
    c.modResults.contents = setIncomingIntents(c.modResults.contents);
    return c;
  });
module.exports.setIncomingIntents = setIncomingIntents;
