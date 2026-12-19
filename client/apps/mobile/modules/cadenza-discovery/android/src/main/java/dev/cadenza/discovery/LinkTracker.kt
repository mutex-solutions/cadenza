package dev.cadenza.discovery

/**
 * Remembers each Wi-Fi network's interface and addresses, so discovery
 * restarts only when one of them really changes: a new network, a lost one,
 * or another interface or address. Signal-strength and other capability
 * updates change neither and never rebind the socket. Pure, for unit tests.
 */
internal class LinkTracker {
  private val links = HashMap<String, String>()

  /** Records network's link; true when it is new or its link changed. */
  @Synchronized
  fun update(network: String, interfaceName: String?, addresses: List<String>): Boolean {
    val key = (interfaceName ?: "") + "|" + addresses.sorted().joinToString(",")
    return links.put(network, key) != key
  }

  /** Forgets a lost network; true when it was known. */
  @Synchronized
  fun remove(network: String): Boolean = links.remove(network) != null

  @Synchronized
  fun clear() = links.clear()
}
