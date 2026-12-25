package dev.cadenza.sideways

import kotlin.math.abs

/**
 * Whose a touch is: decided once, when the finger has moved as far as Android's scroll views wait for (slop), and kept
 * until the finger lifts. Until then nobody around may take it.
 */
class TouchDirection(private val slop: Float) {
  enum class Owner { UNDECIDED, INSIDE, PAGE }

  var owner = Owner.PAGE
    private set
  private var x = 0f
  private var y = 0f

  /** A finger came down. sideways: whether something under it can scroll sideways; null while nobody has said so yet. */
  fun down(x: Float, y: Float, sideways: Boolean?) {
    this.x = x
    this.y = y
    owner = if (sideways == false) Owner.PAGE else Owner.UNDECIDED
  }

  fun move(x: Float, y: Float) {
    if (owner != Owner.UNDECIDED) return
    val across = abs(x - this.x)
    val along = abs(y - this.y)
    if (across <= slop && along <= slop) return
    owner = if (across > along) Owner.INSIDE else Owner.PAGE
  }

  /** The late answer that nothing under the finger scrolls sideways: the page may have the touch after all. */
  fun nothingSideways() {
    owner = Owner.PAGE
  }

  /** A second finger (a pinch), or a child that asked for the touch itself: as without this view. */
  fun leave() {
    if (owner == Owner.UNDECIDED) owner = Owner.PAGE
  }
}
