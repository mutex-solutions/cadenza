package dev.cadenza.keyboard

import android.content.Context
import android.view.View
import android.view.inputmethod.InputMethodManager
import android.webkit.WebView
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import expo.modules.kotlin.functions.Queues
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/**
 * Brings the keyboard up for the WebView in focus. A page that takes the caret by script has no keyboard until it is
 * tapped, and the system turns the request down until the page has the focus and its caret: so it is asked a few times.
 */
class CadenzaKeyboardModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("CadenzaKeyboard")

    AsyncFunction("show") { ask(TRIES) }.runOnQueue(Queues.MAIN)
  }

  private fun ask(left: Int) {
    val window = appContext.currentActivity?.window?.decorView ?: return
    val focus = window.findFocus()
    // The person may have gone to another text field meanwhile: it keeps its own keyboard.
    if (left == 0 || isUp(window) || (focus != null && focus !is WebView && focus.onCheckIsTextEditor())) return
    // The page gets the focus by another way than this call, often a moment later.
    if (focus is WebView) {
      val keyboard = focus.context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager
      keyboard.showSoftInput(focus, 0)
    }
    window.postDelayed({ ask(left - 1) }, WAIT_MS)
  }

  private fun isUp(view: View): Boolean =
    ViewCompat.getRootWindowInsets(view)?.isVisible(WindowInsetsCompat.Type.ime()) == true

  private companion object {
    const val TRIES = 20
    const val WAIT_MS = 100L
  }
}
