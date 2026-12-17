package dev.cadenza.discovery

import org.json.JSONException
import org.json.JSONObject
import java.security.SecureRandom

/** The wire format of Cadenza LAN discovery: multicast group, probe payload and announce filter. */
internal object DiscoveryWire {
  const val GROUP_HOST = "239.255.77.77"
  const val GROUP_PORT = 53320
  const val PROTOCOL_VERSION = 1
  const val MAX_DATAGRAM = 2048

  private const val BASE64_URL = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"

  /** A fresh probe datagram with a random 16-byte, base64url (no padding) nonce. */
  fun probePayload(random: SecureRandom): ByteArray {
    val nonceBytes = ByteArray(16)
    random.nextBytes(nonceBytes)
    val nonce = encodeBase64Url(nonceBytes)
    return JSONObject()
      .put("cadenza", PROTOCOL_VERSION)
      .put("type", "probe")
      .put("nonce", nonce)
      .toString()
      .toByteArray(Charsets.UTF_8)
  }

  /**
   * Parses a valid announce datagram into the object JavaScript receives, or null.
   * Field values are passed through without string coercion so TypeScript rejects
   * wrong types exactly as it does for the Swift module.
   */
  fun parseAnnounce(data: ByteArray, length: Int): Map<String, Any?>? {
    if (length <= 0 || length > MAX_DATAGRAM) return null
    val json = try {
      JSONObject(String(data, 0, length, Charsets.UTF_8))
    } catch (_: JSONException) {
      return null
    }
    val version = json.opt("cadenza")
    if (version !is Number || version.toInt() != PROTOCOL_VERSION || version.toDouble() != 1.0) return null
    if (json.opt("type") != "announce") return null
    return linkedMapOf(
      "cadenza" to (version as Any),
      "type" to "announce",
      "server_id" to primitive(json, "server_id"),
      "name" to primitive(json, "name"),
      "mode" to primitive(json, "mode"),
      "url" to primitive(json, "url"),
      "version" to primitive(json, "version"),
    )
  }

  private fun primitive(json: JSONObject, key: String): Any? {
    val value = json.opt(key)
    if (value == null || value === JSONObject.NULL) return null
    if (value is String || value is Number || value is Boolean) return value
    return null
  }

  private fun encodeBase64Url(bytes: ByteArray): String {
    val out = StringBuilder((bytes.size * 4 + 2) / 3)
    var index = 0
    while (index + 2 < bytes.size) {
      val chunk = ((bytes[index].toInt() and 0xff) shl 16) or
        ((bytes[index + 1].toInt() and 0xff) shl 8) or
        (bytes[index + 2].toInt() and 0xff)
      out.append(BASE64_URL[(chunk ushr 18) and 63])
      out.append(BASE64_URL[(chunk ushr 12) and 63])
      out.append(BASE64_URL[(chunk ushr 6) and 63])
      out.append(BASE64_URL[chunk and 63])
      index += 3
    }
    when (bytes.size - index) {
      1 -> {
        val chunk = (bytes[index].toInt() and 0xff) shl 16
        out.append(BASE64_URL[(chunk ushr 18) and 63])
        out.append(BASE64_URL[(chunk ushr 12) and 63])
      }
      2 -> {
        val chunk = ((bytes[index].toInt() and 0xff) shl 16) or ((bytes[index + 1].toInt() and 0xff) shl 8)
        out.append(BASE64_URL[(chunk ushr 18) and 63])
        out.append(BASE64_URL[(chunk ushr 12) and 63])
        out.append(BASE64_URL[(chunk ushr 6) and 63])
      }
    }
    return out.toString()
  }
}
