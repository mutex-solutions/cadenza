package dev.cadenza.discovery

/**
 * Counts consecutive failures. failed() is true exactly once, when the streak reaches limit;
 * succeeded() resets it and is true for the first success (and the first after a streak), for one log line.
 * Pure, for unit tests.
 */
internal class FailureStreak(private val limit: Int) {
  private var streak = 0
  private var everSent = false

  @Synchronized
  fun failed(): Boolean = ++streak == limit

  @Synchronized
  fun succeeded(): Boolean {
    val notable = !everSent || streak > 0
    everSent = true
    streak = 0
    return notable
  }
}
