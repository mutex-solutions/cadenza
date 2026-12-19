package dev.cadenza.discovery

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LinkTrackerTest {
  @Test
  fun restartsOnlyWhenTheInterfaceOrAnAddressChanges() {
    val t = LinkTracker()
    assertTrue("a new network", t.update("100", "wlan0", listOf("192.168.1.5/24", "fe80::1/64")))
    assertFalse("the same link, addresses in another order", t.update("100", "wlan0", listOf("fe80::1/64", "192.168.1.5/24")))
    assertTrue("a new address", t.update("100", "wlan0", listOf("192.168.1.9/24", "fe80::1/64")))
    assertTrue("another interface", t.update("100", "wlan1", listOf("192.168.1.9/24", "fe80::1/64")))
    assertTrue("a lost network", t.remove("100"))
    assertFalse("lost twice", t.remove("100"))
  }
}
