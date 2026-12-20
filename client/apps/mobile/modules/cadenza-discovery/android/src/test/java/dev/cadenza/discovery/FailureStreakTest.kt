package dev.cadenza.discovery

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FailureStreakTest {
  @Test
  fun reportsOncePerStreakAndLogsTheFirstSend() {
    val s = FailureStreak(2)
    assertTrue("the first send is worth a log line", s.succeeded())
    assertFalse("later sends are not", s.succeeded())
    assertFalse("one failure is retried", s.failed())
    assertTrue("the second in a row is reported", s.failed())
    assertFalse("and only once", s.failed())
    assertTrue("a send after a streak is logged", s.succeeded())
    assertFalse(s.failed())
    assertTrue("a new streak reports again", s.failed())
  }
}
