package dev.cadenza.discovery

import android.content.Context
import android.net.ConnectivityManager
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.util.Log

private const val TAG = "CadenzaDiscovery"

/**
 * Watches Wi-Fi so discovery can restart on the new interface: joining the
 * multicast group once goes stale after a Wi-Fi switch. It calls onChange
 * only when a Wi-Fi network comes or goes, or its interface or addresses
 * change (LinkTracker); capability updates such as signal strength don't.
 */
internal class NetworkWatcher(context: Context, private val onChange: () -> Unit) {
  private val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
  private val links = LinkTracker()
  private var registered = false

  private val callback = object : ConnectivityManager.NetworkCallback() {
    override fun onAvailable(network: Network) {
      val props = manager?.getLinkProperties(network)
      if (props == null || changed(network, props)) onChange()
    }

    override fun onLost(network: Network) {
      if (links.remove(network.toString())) onChange()
    }

    override fun onLinkPropertiesChanged(network: Network, linkProperties: LinkProperties) {
      if (changed(network, linkProperties)) onChange()
    }
  }

  private fun changed(network: Network, props: LinkProperties): Boolean =
    links.update(network.toString(), props.interfaceName, props.linkAddresses.map { it.toString() })

  fun start() {
    val cm = manager ?: return
    if (registered) return
    val request = NetworkRequest.Builder()
      .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
      .build()
    try {
      cm.registerNetworkCallback(request, callback)
      registered = true
    } catch (e: RuntimeException) {
      Log.w(TAG, "Could not watch Wi-Fi changes", e)
    }
  }

  fun stop() {
    val cm = manager ?: return
    if (!registered) return
    try {
      cm.unregisterNetworkCallback(callback)
    } catch (e: RuntimeException) {
      Log.w(TAG, "Could not stop watching Wi-Fi changes", e)
    } finally {
      registered = false
      links.clear()
    }
  }
}
