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
      startSessionLocked(context)
    }
  }

  private fun startSessionLocked(context: Context) {
    if (session != null) return
    var next: DiscoverySession? = null
    try {
      val created = DiscoverySession(context, { announce -> sendEvent("onAnnounce", announce) }) { message ->
        sendEvent("onError", mapOf("message" to message))
      }
      next = created
      created.start()
      session = created
    } catch (e: Exception) {
      Log.w(TAG, "Could not start LAN discovery", e)
      next?.close()
      sendEvent("onError", mapOf("message" to (e.message ?: "Could not start LAN discovery")))
    }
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
      val currentWatcher = watcher
      watcher = null
      current to currentWatcher
    }
    mainHandler.removeCallbacks(restartTask)
    watch?.stop()
    old?.close()
  }
}
