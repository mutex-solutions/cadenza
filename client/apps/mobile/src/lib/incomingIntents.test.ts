import { describe, expect, it } from "vitest";
import plugin from "../../plugins/incoming-intents.js";

const { setIncomingIntents } = plugin;

const ACTIVITY = `package solutions.mutex.cadenza

import android.os.Bundle
import com.facebook.react.ReactActivity

class MainActivity : ReactActivity() {
  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(null)
  }
}
`;

describe("incoming intents config plugin", () => {
  it("hands a tap that arrives before React has loaded to expo-notifications", () => {
    const out = setIncomingIntents(ACTIVITY);
    expect(out).toContain("import android.content.Intent\n");
    expect(out).toContain("import expo.modules.notifications.notifications.NotificationManager\n");
    expect(out).toContain("override fun onNewIntent(intent: Intent) {\n    super.onNewIntent(intent)");
    const early = out.indexOf("if (reactHost?.currentReactContext != null) return");
    expect(early).toBeGreaterThan(0);
    expect(out.indexOf('extras.containsKey("google.message_id")')).toBeGreaterThan(early);
    expect(out).toContain("NotificationManager.onNotificationResponseFromExtras(extras)");
    // Inside the class: the file still ends with the class's closing brace.
    expect(out.trimEnd().endsWith("  }\n}")).toBe(true);
    expect(out.indexOf("package solutions.mutex.cadenza")).toBe(0);
  });

  it("hands a link that arrives before React has loaded to expo-linking", () => {
    const out = setIncomingIntents(ACTIVITY);
    expect(out).toContain("import expo.modules.linking.ExpoLinkingModule\n");
    expect(out.indexOf("ExpoLinkingModule.initialURL = intent.data")).toBeGreaterThan(out.indexOf("currentReactContext != null) return"));
  });

  it("hands over every share, the one that starts the app and each later one", () => {
    const out = setIncomingIntents(ACTIVITY);
    expect(out).toContain("import dev.cadenza.share.SharedIntents\n");
    expect(out).toContain("    SharedIntents.offer(intent)\n    super.onCreate(null)");
    expect(out).toContain("super.onNewIntent(intent)\n    SharedIntents.offer(intent)");
  });

  it("drops what a restored activity was first started with, before anything reads the intent", () => {
    const out = setIncomingIntents(ACTIVITY);
    const guard = out.indexOf(
      "if (savedInstanceState != null || (intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) {\n" +
        "      intent = Intent(this, MainActivity::class.java)\n    }",
    );
    expect(guard).toBeGreaterThan(out.indexOf("override fun onCreate("));
    expect(guard).toBeLessThan(out.indexOf("SharedIntents.offer(intent)"));
    expect(guard).toBeLessThan(out.indexOf("super.onCreate(null)"));
  });

  it("changes the file once", () => {
    const once = setIncomingIntents(ACTIVITY);
    expect(setIncomingIntents(once)).toBe(once);
  });

  it("fails loudly on an activity it can't change", () => {
    expect(() => setIncomingIntents("class MainActivity")).toThrow(/not a Kotlin class file/);
    expect(() => setIncomingIntents(ACTIVITY.replace("onCreate(saved", "onNewIntent(saved"))).toThrow(/already has onNewIntent/);
    expect(() => setIncomingIntents(ACTIVITY.replace("super.onCreate(null)", ""))).toThrow(/no onCreate/);
  });
});
