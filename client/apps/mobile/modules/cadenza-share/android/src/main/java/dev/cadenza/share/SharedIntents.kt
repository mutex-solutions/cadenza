package dev.cadenza.share

import android.content.Intent

/**
 * The share that waits for JavaScript. The activity offers each intent it gets, also before React has loaded;
 * only shares are kept, and a newer one replaces one nobody took.
 */
object SharedIntents {
  private var waiting: Intent? = null

  /** Hears that a share arrived. */
  internal var onArrive: (() -> Unit)? = null

  fun offer(intent: Intent?) {
    if (intent?.action != Intent.ACTION_SEND && intent?.action != Intent.ACTION_SEND_MULTIPLE) return
    synchronized(this) { waiting = intent }
    onArrive?.invoke()
  }

  internal fun take(): Intent? = synchronized(this) { waiting.also { waiting = null } }
}
