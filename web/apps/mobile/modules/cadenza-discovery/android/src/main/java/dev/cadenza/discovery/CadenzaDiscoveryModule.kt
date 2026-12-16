package dev.cadenza.discovery

import android.util.Log
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

private const val TAG = "CadenzaDiscovery"

/** Expo module: starts and stops LAN server discovery and emits announces. */
class CadenzaDiscoveryModule : Module() {
  private val stateLock = Any()
  private var session: DiscoverySession? = null

  override fun definition() = ModuleDefinition {
    Name("CadenzaDiscovery")
    Events("onAnnounce")

    Function("start") { start() }
    Function("stop") { stop() }
    OnDestroy { stop() }
  }

  private fun start() {
    val context = appContext.reactContext ?: return
    synchronized(stateLock) {
      if (session != null) return
      var next: DiscoverySession? = null
      try {
        val created = DiscoverySession(context.applicationContext) { announce -> sendEvent("onAnnounce", announce) }
        next = created
        created.start()
        session = created
      } catch (e: Exception) {
        Log.w(TAG, "Could not start LAN discovery", e)
        next?.close()
      }
    }
  }

  private fun stop() {
    val current = synchronized(stateLock) {
      val active = session
      session = null
      active
    }
    current?.close()
  }
}
