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
  /** Counts touches; the number of the one going on, or 0 between two. */
  private var count = 0
  private var current = 0
  /** The page got the touch at the last move, too late to have seen it. */
  private var unseen = false

  /**
   * A finger came down. sideways: whether something under it can scroll sideways; null while nobody has said so yet.
   * Returns the number of this touch, for [nothingSideways].
   */
  fun down(x: Float, y: Float, sideways: Boolean?): Int {
    this.x = x
    this.y = y
    unseen = false
    current = ++count
    owner = if (sideways == false) Owner.PAGE else Owner.UNDECIDED
    return current
  }

  fun move(x: Float, y: Float) {
    unseen = false
    if (owner != Owner.UNDECIDED) return
    val across = abs(x - this.x)
    val along = abs(y - this.y)
    if (across <= slop && along <= slop) return
    owner = if (across > along) Owner.INSIDE else Owner.PAGE
    unseen = owner == Owner.PAGE
  }

  /** The late answer about a touch that nothing under it scrolls sideways: the page may have it, if it still goes on. */
  fun nothingSideways(touch: Int) {
    if (touch == current) owner = Owner.PAGE
  }

  /**
   * The finger lifted, or the touch was taken away. Returns whether the page never saw the move that gave it the touch:
   * a flick can be so short that no other one follows.
   */
  fun end(): Boolean {
    current = 0
    return unseen.also { unseen = false }
  }

  /** A second finger (a pinch), or a child that asked for the touch itself: as without this view. */
  fun leave() {
    unseen = false
    if (owner == Owner.UNDECIDED) owner = Owner.PAGE
  }
}
