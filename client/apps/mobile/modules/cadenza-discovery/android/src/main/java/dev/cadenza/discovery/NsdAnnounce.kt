package dev.cadenza.discovery

/** The DNS-SD service type the server advertises (mDNS). */
internal const val SERVICE_TYPE = "_cadenza._tcp"

/**
 * Turns a resolved _cadenza._tcp service into the same announce map the UDP
 * path emits, so TypeScript validates, dedupes and expires both alike.
 * Null without a Cadenza TXT record, an id, a usable port or an IPv4 host.
 * Pure, for unit tests.
 */
internal object NsdAnnounce {
  private val ipv4 = Regex("""^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$""")

  fun make(name: String, host: String?, port: Int, txt: Map<String, ByteArray?>): Map<String, Any?>? {
    fun text(key: String) = txt[key]?.toString(Charsets.UTF_8)
    if (text("cadenza") != "1") return null
    val id = text("id")?.takeIf { it.isNotEmpty() } ?: return null
    if (port !in 1..65535) return null
    val h = host?.substringBefore('%') ?: return null
    val m = ipv4.matchEntire(h) ?: return null
    if (m.groupValues.drop(1).any { it.toInt() > 255 }) return null
    return linkedMapOf(
      "cadenza" to 1,
      "type" to "announce",
      "server_id" to id,
      "name" to (text("name")?.takeIf { it.isNotEmpty() } ?: name),
      "mode" to text("mode"),
      "url" to "http://$h:$port",
      "version" to text("version"),
    )
  }
}
