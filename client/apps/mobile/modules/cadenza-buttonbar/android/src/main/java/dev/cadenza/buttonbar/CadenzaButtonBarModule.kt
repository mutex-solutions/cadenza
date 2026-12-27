package dev.cadenza.buttonbar

import androidx.core.view.WindowCompat
import expo.modules.kotlin.functions.Queues
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/**
 * Gives the bar with Back, Home and Recents the look of the app. The system draws the bar's ground and its buttons from
 * this one flag, which is otherwise set only when the window is made.
 */
class CadenzaButtonBarModule : Module() {
  private var light: Boolean? = null

  override fun definition() = ModuleDefinition {
    Name("CadenzaButtonBar")

    AsyncFunction("setLook") { look: String ->
      light = look == "light"
      show()
    }.runOnQueue(Queues.MAIN)

    // Android makes a new window for some changes of its settings, such as the text size.
    OnActivityEntersForeground { show() }
  }

  private fun show() {
    val look = light ?: return
    val window = appContext.currentActivity?.window ?: return
    WindowCompat.getInsetsController(window, window.decorView).isAppearanceLightNavigationBars = look
  }
}
