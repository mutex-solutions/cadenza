package dev.cadenza.discovery

import org.junit.Assert.assertEquals
import org.junit.Test

class PresentServicesTest {
  private fun announce(id: String) = mapOf<String, Any?>("server_id" to id)

  @Test
  fun keepsAServiceUntilItIsLost() {
    val p = PresentServices()
    p.found("Home", announce("home"))
    p.found("Work", announce("work"))
    assertEquals(listOf(announce("home"), announce("work")), p.announces())
    p.lost("Home")
    assertEquals(listOf(announce("work")), p.announces())
    p.lost("Never seen")
    assertEquals(listOf(announce("work")), p.announces())
  }

  @Test
  fun aServiceFoundAgainReplacesItsAnnounce() {
    val p = PresentServices()
    p.found("Home", announce("old"))
    p.found("Home", announce("new"))
    assertEquals(listOf(announce("new")), p.announces())
    p.clear()
    assertEquals(emptyList<Map<String, Any?>>(), p.announces())
  }
}
