package dev.cadenza.discovery

/**
 * The mDNS services found and not yet lost, by service name, with the announce each resolved to.
 * mDNS reports a service once, so the browser announces these again while they last.
 */
internal class PresentServices {
  private val byName = LinkedHashMap<String, Map<String, Any?>>()

  @Synchronized
  fun found(name: String, announce: Map<String, Any?>) {
    byName[name] = announce
  }

  @Synchronized
  fun lost(name: String) {
    byName.remove(name)
  }

  @Synchronized
  fun announces(): List<Map<String, Any?>> = byName.values.toList()

  @Synchronized
  fun clear() = byName.clear()
}
