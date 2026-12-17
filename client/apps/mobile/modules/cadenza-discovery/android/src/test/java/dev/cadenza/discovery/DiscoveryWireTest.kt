package dev.cadenza.discovery

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.security.SecureRandom
import java.util.Base64

class DiscoveryWireTest {
  private fun announce(overrides: Map<String, Any?> = emptyMap()): JSONObject {
    val json = JSONObject()
      .put("cadenza", 1)
      .put("type", "announce")
      .put("server_id", "home")
      .put("name", "Home server")
      .put("mode", "local")
      .put("url", "http://192.168.1.5:7380")
      .put("version", "0.2.4")
    for ((key, value) in overrides) {
      if (value == null) json.remove(key) else json.put(key, value)
    }
    return json
  }

  private fun parse(json: JSONObject): Map<String, Any?>? {
    val bytes = json.toString().toByteArray(Charsets.UTF_8)
    return DiscoveryWire.parseAnnounce(bytes, bytes.size)
  }

  @Test
  fun parsesAValidAnnounceWithoutCoercingFieldTypes() {
    val parsed = parse(announce())
    assertEquals("home", parsed?.get("server_id"))
    assertEquals("Home server", parsed?.get("name"))
    assertEquals("local", parsed?.get("mode"))
    assertEquals("http://192.168.1.5:7380", parsed?.get("url"))
    assertEquals("0.2.4", parsed?.get("version"))

    val numericId = announce(mapOf("server_id" to 7))
    val kept = parse(numericId)
    assertTrue(kept?.get("server_id") is Number)
    assertEquals(7, kept?.get("server_id"))

    val objectName = announce(mapOf("name" to mapOf("nested" to true)))
    assertNull(parse(objectName)?.get("name"))
  }

  @Test
  fun rejectsWrongVersionWrongTypeAndMalformedOrOversizedDatagrams() {
    assertNull(parse(announce(mapOf("cadenza" to 2))))
    assertNull(parse(announce(mapOf("cadenza" to "1"))))
    assertNull(parse(announce(mapOf("type" to "probe"))))
    assertNull(DiscoveryWire.parseAnnounce("not json".toByteArray(), 8))
    assertNull(DiscoveryWire.parseAnnounce(ByteArray(0), 0))
    val oversized = ByteArray(DiscoveryWire.MAX_DATAGRAM + 1) { ' '.code.toByte() }
    assertNull(DiscoveryWire.parseAnnounce(oversized, oversized.size))
  }

  @Test
  fun probeHasVersionOneTypeProbeAndA16ByteBase64UrlNonce() {
    val first = JSONObject(String(DiscoveryWire.probePayload(SecureRandom()), Charsets.UTF_8))
    val second = JSONObject(String(DiscoveryWire.probePayload(SecureRandom()), Charsets.UTF_8))
    assertEquals(1, first.getInt("cadenza"))
    assertEquals("probe", first.getString("type"))
    val nonce = first.getString("nonce")
    assertTrue("nonce must be base64url without padding: $nonce", nonce.matches(Regex("^[A-Za-z0-9_-]{22}$")))
    assertEquals(16, Base64.getUrlDecoder().decode(nonce).size)
    assertTrue(nonce != second.getString("nonce"))
  }
}
