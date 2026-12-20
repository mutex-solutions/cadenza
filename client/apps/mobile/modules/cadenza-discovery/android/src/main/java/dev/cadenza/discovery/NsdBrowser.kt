package dev.cadenza.discovery

import android.content.Context
import android.net.nsd.NsdManager
import android.net.nsd.NsdServiceInfo
import android.util.Log

private const val TAG = "CadenzaDiscovery"

/**
 * Browses for _cadenza._tcp with Android's own service discovery (no
 * multicast lock needed) and resolves each server one at a time, as
 * NsdManager allows before API 34.
 */
internal class NsdBrowser(
  context: Context,
  private val emit: (Map<String, Any?>) -> Unit,
  private val fail: (String) -> Unit,
) {
  private val nsd = context.getSystemService(Context.NSD_SERVICE) as? NsdManager
  private val queue = ArrayDeque<NsdServiceInfo>()
  private var resolving = false
  private var started = false

  @Volatile
  private var active = false

  private val listener = object : NsdManager.DiscoveryListener {
    override fun onDiscoveryStarted(serviceType: String) {
      Log.i(TAG, "Browsing for $SERVICE_TYPE")
    }
    override fun onServiceFound(info: NsdServiceInfo) = enqueue(info)
    override fun onServiceLost(info: NsdServiceInfo) {}
    override fun onDiscoveryStopped(serviceType: String) {}
    override fun onStartDiscoveryFailed(serviceType: String, errorCode: Int) {
      started = false
      if (active) fail("Could not browse the local network (code $errorCode)")
    }
    override fun onStopDiscoveryFailed(serviceType: String, errorCode: Int) {}
  }

  fun start() {
    val manager = nsd ?: throw IllegalStateException("This phone has no network service discovery")
    active = true
    manager.discoverServices(SERVICE_TYPE, NsdManager.PROTOCOL_DNS_SD, listener)
    started = true
  }

  fun stop() {
    active = false
    synchronized(queue) { queue.clear() }
    if (!started) return
    started = false
    try {
      nsd?.stopServiceDiscovery(listener)
    } catch (e: IllegalArgumentException) {
      Log.d(TAG, "Stopping service discovery", e)
    }
  }

  private fun enqueue(info: NsdServiceInfo) {
    synchronized(queue) {
      queue.addLast(info)
      if (resolving) return
      resolving = true
    }
    next()
  }

  private fun next() {
    val info = synchronized(queue) {
      val n = queue.removeFirstOrNull()
      if (n == null) resolving = false
      n
    } ?: return
    if (!active) return
    @Suppress("DEPRECATION")
    nsd?.resolveService(
      info,
      object : NsdManager.ResolveListener {
        override fun onServiceResolved(resolved: NsdServiceInfo) {
          @Suppress("DEPRECATION")
          val host = resolved.host?.hostAddress
          NsdAnnounce.make(resolved.serviceName, host, resolved.port, resolved.attributes)?.let { if (active) emit(it) }
          next()
        }

        override fun onResolveFailed(failed: NsdServiceInfo, errorCode: Int) {
          Log.d(TAG, "Could not resolve ${failed.serviceName} (code $errorCode)")
          next()
        }
      },
    ) ?: next()
  }
}
