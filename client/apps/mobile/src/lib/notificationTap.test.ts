import { describe, expect, it } from "vitest";
import plugin from "../../plugins/notification-tap.js";

const { setNotificationTap } = plugin;

const ACTIVITY = `package dev.cadenza.app

import android.os.Bundle
import com.facebook.react.ReactActivity

class MainActivity : ReactActivity() {
  override fun onCreate(savedInstanceState: Bundle?) {
    super.onCreate(null)
  }
}
`;

describe("notification tap config plugin", () => {
  it("hands a tap that arrives before React has loaded to expo-notifications", () => {
    const out = setNotificationTap(ACTIVITY);
    expect(out).toContain("import android.content.Intent\n");
    expect(out).toContain("import expo.modules.notifications.notifications.NotificationManager\n");
    expect(out).toContain("override fun onNewIntent(intent: Intent) {\n    super.onNewIntent(intent)");
    expect(out).toContain('extras.containsKey("google.message_id") && reactHost?.currentReactContext == null');
    expect(out).toContain("NotificationManager.onNotificationResponseFromExtras(extras)");
    // Inside the class: the file still ends with the class's closing brace.
    expect(out.trimEnd().endsWith("  }\n}")).toBe(true);
    expect(out.indexOf("package dev.cadenza.app")).toBe(0);
  });

  it("drops the tap a restored activity was first started with, before Expo reads the intent", () => {
    const out = setNotificationTap(ACTIVITY);
    const guard = out.indexOf(
      "if (savedInstanceState != null || (intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) {\n" +
        '      intent.removeExtra("google.message_id")\n    }',
    );
    expect(guard).toBeGreaterThan(out.indexOf("override fun onCreate("));
    expect(guard).toBeLessThan(out.indexOf("super.onCreate(null)"));
  });

  it("changes the file once", () => {
    const once = setNotificationTap(ACTIVITY);
    expect(setNotificationTap(once)).toBe(once);
  });

  it("fails loudly on an activity it can't change", () => {
    expect(() => setNotificationTap("class MainActivity")).toThrow(/not a Kotlin class file/);
    expect(() => setNotificationTap(ACTIVITY.replace("onCreate(saved", "onNewIntent(saved"))).toThrow(/already has onNewIntent/);
    expect(() => setNotificationTap(ACTIVITY.replace("super.onCreate(null)", ""))).toThrow(/no onCreate/);
  });
});
