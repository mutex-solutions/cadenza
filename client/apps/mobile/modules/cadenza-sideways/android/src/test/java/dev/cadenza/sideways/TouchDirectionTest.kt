package dev.cadenza.sideways

import dev.cadenza.sideways.TouchDirection.Owner
import kotlin.math.cos
import kotlin.math.sin
import org.junit.Assert.assertEquals
import org.junit.Test

class TouchDirectionTest {
  private val slop = 21f
  private var nth = 0

  /** A swipe of 500 px in 6 steps, as a quick finger gives them; degrees from flat. */
  private fun swipe(degrees: Double, sideways: Boolean? = true): TouchDirection {
    val touch = TouchDirection(slop)
    nth = touch.down(800f, 1400f, sideways)
    val a = Math.toRadians(degrees)
    for (i in 1..6) touch.move(800f - (cos(a) * 500 * i / 6).toFloat(), 1400f - (sin(a) * 500 * i / 6).toFloat())
    return touch
  }

  @Test
  fun `a quick swipe that is mostly sideways stays inside`() {
    for (d in listOf(0.0, 20.0, 25.0, 30.0, 35.0, 44.0, -35.0, 150.0)) assertEquals("$d degrees", Owner.INSIDE, swipe(d).owner)
  }

  @Test
  fun `a swipe that is mostly up or down is the page's`() {
    for (d in listOf(46.0, 60.0, 90.0, -60.0, 120.0)) assertEquals("$d degrees", Owner.PAGE, swipe(d).owner)
  }

  @Test
  fun `nobody takes a finger that has hardly moved`() {
    val touch = TouchDirection(slop)
    touch.down(0f, 0f, null)
    touch.move(20f, 20f)
    assertEquals(Owner.UNDECIDED, touch.owner)
  }

  @Test
  fun `the direction is decided once`() {
    val touch = TouchDirection(slop)
    touch.down(0f, 0f, true)
    touch.move(30f, 10f)
    touch.move(30f, 900f)
    assertEquals(Owner.INSIDE, touch.owner)
    touch.down(0f, 0f, true)
    touch.move(10f, 30f)
    touch.move(900f, 30f)
    assertEquals(Owner.PAGE, touch.owner)
  }

  @Test
  fun `where nothing scrolls sideways the page has every swipe, also when that is said late`() {
    assertEquals(Owner.PAGE, swipe(10.0, sideways = false).owner)
    val late = swipe(10.0, sideways = null)
    assertEquals(Owner.INSIDE, late.owner)
    late.nothingSideways(nth)
    assertEquals(Owner.PAGE, late.owner)
  }

  @Test
  fun `a second finger before the direction is known gives the touch back, later it changes nothing`() {
    val touch = TouchDirection(slop)
    touch.down(0f, 0f, true)
    touch.leave()
    assertEquals(Owner.PAGE, touch.owner)
    val decided = swipe(10.0)
    decided.leave()
    assertEquals(Owner.INSIDE, decided.owner)
  }

  @Test
  fun `an answer that comes after its touch changes nothing, also not during the next one`() {
    val touch = TouchDirection(slop)
    val text = touch.down(0f, 0f, null)
    touch.end()
    touch.nothingSideways(text)
    assertEquals(Owner.UNDECIDED, touch.owner)
    val tabs = touch.down(0f, 0f, true)
    touch.nothingSideways(text)
    touch.move(30f, 10f)
    assertEquals(Owner.INSIDE, touch.owner)
    touch.nothingSideways(tabs)
    assertEquals(Owner.PAGE, touch.owner)
  }

  @Test
  fun `a flick with one move up or down is shown to the page again, any other touch is not`() {
    val touch = TouchDirection(slop)
    fun flick(vararg moves: Pair<Float, Float>): Boolean {
      touch.down(0f, 0f, true)
      for ((x, y) in moves) touch.move(x, y)
      return touch.end()
    }
    assertEquals(true, flick(10f to 300f))
    assertEquals(false, touch.end())
    // The page itself had the second move.
    assertEquals(false, flick(10f to 300f, 20f to 600f))
    assertEquals(false, flick(300f to 10f))
    assertEquals(false, flick(5f to 5f))
    touch.down(0f, 0f, false)
    touch.move(10f, 300f)
    assertEquals(false, touch.end())
  }
}
