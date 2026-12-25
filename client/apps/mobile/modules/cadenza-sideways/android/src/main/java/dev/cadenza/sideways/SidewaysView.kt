package dev.cadenza.sideways

import android.annotation.SuppressLint
import android.content.Context
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.ViewGroup
import android.webkit.WebView
import android.widget.HorizontalScrollView
import dev.cadenza.sideways.TouchDirection.Owner
import expo.modules.kotlin.AppContext
import expo.modules.kotlin.views.ExpoView

/**
 * Around a web page or a sideways list: keeps the scroll views outside from taking a touch until its direction is known,
 * and to the end when it is sideways ([TouchDirection]). What is inside gets every event as before.
 */
@SuppressLint("ViewConstructor")
class SidewaysView(context: Context, appContext: AppContext) : ExpoView(context, appContext) {
  /** dp from the window's left edge in which a touch is the screen's own (a swipe that opens the sidebar). */
  var edge = 0f
  private val density = resources.displayMetrics.density
  private val touch = TouchDirection(ViewConfiguration.get(context).scaledTouchSlop.toFloat())
  /** Counts touches, so an answer that comes after its touch changes nothing. */
  private var nth = 0
  private var list = false

  // React Native lays the children out.
  override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) = Unit

  override fun dispatchTouchEvent(ev: MotionEvent): Boolean {
    when (ev.actionMasked) {
      MotionEvent.ACTION_DOWN -> down(ev)
      MotionEvent.ACTION_POINTER_DOWN -> change { touch.leave() }
      MotionEvent.ACTION_MOVE -> change { touch.move(ev.x, ev.y) }
    }
    return super.dispatchTouchEvent(ev)
  }

  /** A child that asks for the touch itself gets it (a web page that scrolls by itself), but a list not against the direction. */
  override fun requestDisallowInterceptTouchEvent(disallow: Boolean) {
    if (disallow && list && touch.owner == Owner.PAGE) return
    if (disallow) touch.leave()
    super.requestDisallowInterceptTouchEvent(disallow)
  }

  private fun down(ev: MotionEvent) {
    nth++
    val inside = scroller(this)
    list = inside is HorizontalScrollView
    val at = IntArray(2).also(::getLocationInWindow)
    val sideways = when {
      at[0] + ev.x < edge * density -> false
      inside is HorizontalScrollView -> inside.canScrollHorizontally(1) || inside.canScrollHorizontally(-1)
      inside is WebView -> null
      else -> false
    }
    touch.down(ev.x, ev.y, sideways)
    if (touch.owner == Owner.PAGE) return
    hold(true)
    if (inside is WebView) ask(inside, ev, nth)
  }

  /** The page says whether something under the finger scrolls sideways. Its answer may come after the direction is known. */
  private fun ask(web: WebView, ev: MotionEvent, asked: Int) {
    val x = ev.x / density
    val y = ev.y / density
    web.evaluateJavascript("!window.__cz||!window.__cz.sideways||window.__cz.sideways($x,$y)") {
      if (it == "false" && asked == nth) change { touch.nothingSideways() }
    }
  }

  private inline fun change(step: () -> Unit) {
    val before = touch.owner
    step()
    if (before != Owner.PAGE && touch.owner == Owner.PAGE) hold(false)
  }

  private fun hold(on: Boolean) = parent?.requestDisallowInterceptTouchEvent(on)

  private fun scroller(v: View): View? {
    if (v is WebView || v is HorizontalScrollView) return v
    if (v is ViewGroup) for (i in 0 until v.childCount) scroller(v.getChildAt(i))?.let { return it }
    return null
  }
}
