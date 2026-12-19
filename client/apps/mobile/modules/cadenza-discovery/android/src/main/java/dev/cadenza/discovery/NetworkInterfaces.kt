package dev.cadenza.discovery

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import java.net.NetworkInterface

/**
 * The local network's interface: Wi-Fi first, else Ethernet (docks and
 * emulators). Never a cellular one: discovery has nothing to find there,
 * so with neither it is null and the caller reports an error.
 */
internal fun lanInterface(context: Context): NetworkInterface? {
  val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return null
  for (transport in intArrayOf(NetworkCapabilities.TRANSPORT_WIFI, NetworkCapabilities.TRANSPORT_ETHERNET)) {
    for (network in manager.allNetworks) {
      val capabilities = manager.getNetworkCapabilities(network) ?: continue
      if (!capabilities.hasTransport(transport) || capabilities.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) continue
      val name = manager.getLinkProperties(network)?.interfaceName ?: continue
      val iface = NetworkInterface.getByName(name) ?: continue
      if (iface.isUp && iface.supportsMulticast()) return iface
    }
  }
  return null
}
