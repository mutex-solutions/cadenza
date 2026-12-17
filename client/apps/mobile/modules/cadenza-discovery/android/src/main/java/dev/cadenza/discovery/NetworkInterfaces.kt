package dev.cadenza.discovery

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import java.net.Inet4Address
import java.net.NetworkInterface

/** The Wi-Fi network's interface, when the phone is on Wi-Fi. */
internal fun wifiInterface(context: Context): NetworkInterface? {
  val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return null
  for (network in manager.allNetworks) {
    val capabilities = manager.getNetworkCapabilities(network) ?: continue
    if (!capabilities.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) continue
    val name = manager.getLinkProperties(network)?.interfaceName ?: continue
    val iface = NetworkInterface.getByName(name) ?: continue
    if (iface.isUp) return iface
  }
  return null
}

/** Any up, multicast-capable IPv4 interface, for Ethernet or emulator networks. */
internal fun multicastInterface(): NetworkInterface? {
  val interfaces = NetworkInterface.getNetworkInterfaces() ?: return null
  while (interfaces.hasMoreElements()) {
    val iface = interfaces.nextElement()
    if (!iface.isUp || iface.isLoopback || !iface.supportsMulticast()) continue
    if (hasIpv4(iface)) return iface
  }
  return null
}

private fun hasIpv4(iface: NetworkInterface): Boolean {
  val addresses = iface.inetAddresses
  while (addresses.hasMoreElements()) {
    if (addresses.nextElement() is Inet4Address) return true
  }
  return false
}
