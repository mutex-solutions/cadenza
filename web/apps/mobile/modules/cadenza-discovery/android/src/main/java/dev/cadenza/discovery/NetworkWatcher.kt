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
 * Watches Wi-Fi connectivity changes so discovery can restart on the new
 * interface: joining the multicast group once goes stale after a Wi-Fi switch.
 */
internal class NetworkWatcher(context: Context, private val onChange: () -> Unit) {
  private val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
  private var registered = false

  private val callback = object : ConnectivityManager.NetworkCallback() {
    override fun onAvailable(network: Network) = onChange()

    override fun onLost(network: Network) = onChange()

    override fun onLinkPropertiesChanged(network: Network, linkProperties: LinkProperties) = onChange()

    override fun onCapabilitiesChanged(network: Network, networkCapabilities: NetworkCapabilities) {
      if (networkCapabilities.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) onChange()
    }
  }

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
    }
  }
}
