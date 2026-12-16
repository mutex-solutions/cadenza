package dev.cadenza.discovery

import android.util.Base64
import org.json.JSONException
import org.json.JSONObject
import java.security.SecureRandom

/** The wire format of Cadenza LAN discovery: multicast group, probe payload and announce filter. */
internal object DiscoveryWire {
  const val GROUP_HOST = "239.255.77.77"
  const val GROUP_PORT = 53320
  const val PROTOCOL_VERSION = 1
  const val MAX_DATAGRAM = 2048

  /** A fresh probe datagram with a random base64url nonce. */
  fun probePayload(random: SecureRandom): ByteArray {
    val nonceBytes = ByteArray(16)
    random.nextBytes(nonceBytes)
    val nonce = Base64.encodeToString(nonceBytes, Base64.URL_SAFE or Base64.NO_WRAP or Base64.NO_PADDING)
    return JSONObject()
      .put("cadenza", PROTOCOL_VERSION)
      .put("type", "probe")
      .put("nonce", nonce)
      .toString()
      .toByteArray(Charsets.UTF_8)
  }

  /** Parses a valid announce datagram into the object JavaScript receives, or null. */
  fun parseAnnounce(data: ByteArray, length: Int): Map<String, Any?>? {
    if (length <= 0 || length > MAX_DATAGRAM) return null
    val json = try {
      JSONObject(String(data, 0, length, Charsets.UTF_8))
    } catch (_: JSONException) {
      return null
    }
    val version = json.opt("cadenza")
    if (version !is Number || version.toInt() != PROTOCOL_VERSION || version.toDouble() != 1.0) return null
    if (json.optString("type") != "announce") return null
    return linkedMapOf(
      "cadenza" to PROTOCOL_VERSION,
      "type" to "announce",
      "server_id" to json.optString("server_id"),
      "name" to json.optString("name"),
      "mode" to json.optString("mode"),
      "url" to json.optString("url"),
      "version" to json.optString("version"),
    )
  }
}
