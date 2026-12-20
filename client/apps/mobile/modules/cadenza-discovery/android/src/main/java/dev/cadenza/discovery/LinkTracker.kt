package dev.cadenza.discovery

/**
 * Remembers each Wi-Fi network's interface and addresses, so discovery restarts
 * only when one really changes, never on signal-strength or other capability updates.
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
