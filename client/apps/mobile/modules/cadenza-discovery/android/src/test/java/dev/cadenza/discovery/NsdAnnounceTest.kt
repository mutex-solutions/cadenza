package dev.cadenza.discovery

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class NsdAnnounceTest {
  private fun txt(vararg kv: Pair<String, String>): Map<String, ByteArray?> = kv.associate { it.first to it.second.toByteArray() }

  @Test
  fun mapsAResolvedServiceLikeAUdpAnnounce() {
    val a = NsdAnnounce.make("vm2", "192.168.100.102", 20123, txt("cadenza" to "1", "id" to "srv_1", "mode" to "local", "version" to "0.2.9"))
    assertEquals("http://192.168.100.102:20123", a?.get("url"))
    assertEquals("srv_1", a?.get("server_id"))
    assertEquals("announce", a?.get("type"))
    assertEquals("local", a?.get("mode"))
    assertEquals("vm2", a?.get("name"))
    val named = NsdAnnounce.make("vm2-a1b2c3", "192.168.1.2", 80, txt("cadenza" to "1", "id" to "a", "name" to "Studio"))
    assertEquals("the TXT name is what people see", "Studio", named?.get("name"))
  }

  @Test
  fun refusesWhatIsNotACadenzaServer() {
    assertNull("no TXT", NsdAnnounce.make("x", "192.168.1.2", 80, emptyMap()))
    assertNull("no id", NsdAnnounce.make("x", "192.168.1.2", 80, txt("cadenza" to "1")))
    assertNull("bad port", NsdAnnounce.make("x", "192.168.1.2", 0, txt("cadenza" to "1", "id" to "a")))
    assertNull("IPv6", NsdAnnounce.make("x", "fe80::1", 80, txt("cadenza" to "1", "id" to "a")))
    assertNull("not an address", NsdAnnounce.make("x", "999.1.1.1", 80, txt("cadenza" to "1", "id" to "a")))
  }
}
