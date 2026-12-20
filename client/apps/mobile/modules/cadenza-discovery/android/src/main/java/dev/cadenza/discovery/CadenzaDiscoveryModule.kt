package dev.cadenza.discovery

import android.content.Context
import android.os.Handler
import android.os.Looper
import android.util.Log
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

private const val TAG = "CadenzaDiscovery"
private const val NETWORK_RESTART_DELAY_MS = 300L

/**
 * Expo module: starts and stops LAN server discovery, restarts it when Wi-Fi
 * changes, and emits announces and start/receive failures.
 */
class CadenzaDiscoveryModule : Module() {
  private val stateLock = Any()
  private val mainHandler = Handler(Looper.getMainLooper())
  private var wantRunning = false
  private var session: DiscoverySession? = null
  private var browser: NsdBrowser? = null
  // Each path's last start or run failed; the screen hears an error only when both did.
  private var udpFailed = false
  private var nsdFailed = false
  private var watcher: NetworkWatcher? = null

  private val restartTask = Runnable { restart() }

  override fun definition() = ModuleDefinition {
    Name("CadenzaDiscovery")
    Events("onAnnounce", "onError")

    Function("start") { start() }
    Function("stop") { stop() }
    OnDestroy { stop() }
  }

  private fun start() {
    val context = appContext.reactContext?.applicationContext
    if (context == null) {
      Log.w(TAG, "LAN discovery: no React context")
      sendEvent("onError", mapOf("message" to "Local network discovery isn't ready"))
      return
    }
    synchronized(stateLock) {
      if (wantRunning) {
        if (session == null) startSessionLocked(context)
        return
      }
      wantRunning = true
      watcher = NetworkWatcher(context) { scheduleRestart() }.also { it.start() }
      startBrowserLocked(context)
      startSessionLocked(context)
    }
  }

  private fun startSessionLocked(context: Context) {
    if (session != null) return
    var next: DiscoverySession? = null
    try {
      val created = DiscoverySession(context, { announce -> sendEvent("onAnnounce", announce) }) { message ->
        failed(udp = true, message)
      }
      next = created
      created.start()
      session = created
      udpFailed = false
    } catch (e: Exception) {
      Log.w(TAG, "Could not start LAN discovery", e)
      next?.close()
      failed(udp = true, e.message ?: "Could not start LAN discovery")
    }
  }

  private fun startBrowserLocked(context: Context) {
    if (browser != null) return
    try {
      val created = NsdBrowser(context, { announce -> sendEvent("onAnnounce", announce) }) { message -> failed(udp = false, message) }
      created.start()
      browser = created
      nsdFailed = false
    } catch (e: Exception) {
      Log.w(TAG, "Could not browse for $SERVICE_TYPE", e)
      failed(udp = false, e.message ?: "Could not browse the local network")
    }
  }

  /** One path failed: the screen hears it only when the other has failed too. */
  private fun failed(udp: Boolean, message: String) {
    val both = synchronized(stateLock) {
      if (udp) udpFailed = true else nsdFailed = true
      udpFailed && nsdFailed
    }
    Log.w(TAG, (if (udp) "UDP" else "mDNS") + " discovery: " + message)
    if (both) sendEvent("onError", mapOf("message" to message))
  }

  private fun scheduleRestart() {
    mainHandler.removeCallbacks(restartTask)
    mainHandler.postDelayed(restartTask, NETWORK_RESTART_DELAY_MS)
  }

  private fun restart() {
    val context = appContext.reactContext?.applicationContext ?: return
    synchronized(stateLock) {
      if (!wantRunning) return
      val old = session
      session = null
      old?.close()
      startSessionLocked(context)
    }
  }

  private fun stop() {
    val (old, watch) = synchronized(stateLock) {
      wantRunning = false
      val current = session
      session = null
      browser?.stop()
      browser = null
      udpFailed = false
      nsdFailed = false
      val currentWatcher = watcher
      watcher = null
      current to currentWatcher
    }
    mainHandler.removeCallbacks(restartTask)
    watch?.stop()
    old?.close()
  }
}
