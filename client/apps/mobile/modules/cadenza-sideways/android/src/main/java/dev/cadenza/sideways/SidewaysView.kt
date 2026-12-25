package dev.cadenza.sideways

import android.annotation.SuppressLint
import android.content.Context
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.ViewGroup
import android.webkit.WebView
import android.widget.HorizontalScrollView
import android.widget.ScrollView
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
  private var list = false
  /** The touch's first event and the move that decided it, for a page that has to be shown them again. */
  private var first: MotionEvent? = null
  private var decisive: MotionEvent? = null

  // React Native lays the children out.
  override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) = Unit

  override fun dispatchTouchEvent(ev: MotionEvent): Boolean {
    when (ev.actionMasked) {
      MotionEvent.ACTION_DOWN -> down(ev)
      MotionEvent.ACTION_POINTER_DOWN -> change { touch.leave() }
      MotionEvent.ACTION_MOVE -> {
        val before = touch.owner
        change { touch.move(ev.x, ev.y) }
        if (before != touch.owner) decisive = MotionEvent.obtain(ev)
      }
      MotionEvent.ACTION_UP -> {
        val taken = touch.end() && flick(ev)
        forget()
        if (taken) return cancelInside(ev)
      }
      MotionEvent.ACTION_CANCEL -> {
        touch.end()
        forget()
      }
    }
    return super.dispatchTouchEvent(ev)
  }

  /** What is inside loses the touch, as when a scroll view outside takes it. */
  private fun cancelInside(ev: MotionEvent): Boolean {
    val cancel = MotionEvent.obtain(ev).apply { action = MotionEvent.ACTION_CANCEL }
    return super.dispatchTouchEvent(cancel).also { cancel.recycle() }
  }

  override fun onDetachedFromWindow() {
    touch.end()
    forget()
    super.onDetachedFromWindow()
  }

  private fun forget() {
    first?.recycle()
    decisive?.recycle()
    first = null
    decisive = null
  }

  /** The scroll view outside saw no move of a flick: shows it all of it again. True when it took it. */
  private fun flick(up: MotionEvent): Boolean {
    val page = page() ?: return false
    val move = decisive ?: return false
    showStart(page)
    val taken = show(page, move, page::onInterceptTouchEvent)
    if (taken) show(page, up, page::onTouchEvent)
    return taken
  }

  /** Android's scroll view forgets where a finger started when it may not take it, and with that how fast it is. */
  private fun showStart(page: ScrollView) {
    first?.let { show(page, it, page::onInterceptTouchEvent) }
  }

  private fun show(page: ScrollView, ev: MotionEvent, to: (MotionEvent) -> Boolean): Boolean {
    val here = IntArray(2).also(::getLocationInWindow)
    val there = IntArray(2).also(page::getLocationInWindow)
    val shown = MotionEvent.obtain(ev).apply { offsetLocation((here[0] - there[0]).toFloat(), (here[1] - there[1]).toFloat()) }
    return to(shown).also { shown.recycle() }
  }

  private fun page() = generateSequence(parent) { it.parent }.firstOrNull { it is ScrollView } as ScrollView?

  /** A child that asks for the touch itself gets it (a web page that scrolls by itself), but a list not against the direction. */
  override fun requestDisallowInterceptTouchEvent(disallow: Boolean) {
    if (disallow && list && touch.owner == Owner.PAGE) return
    if (disallow) touch.leave()
    super.requestDisallowInterceptTouchEvent(disallow)
  }

  private fun down(ev: MotionEvent) {
    forget()
    first = MotionEvent.obtain(ev)
    val inside = scroller(this)
    list = inside is HorizontalScrollView
    val at = IntArray(2).also(::getLocationInWindow)
    val sideways = when {
      at[0] + ev.x < edge * density -> false
      inside is HorizontalScrollView -> inside.canScrollHorizontally(1) || inside.canScrollHorizontally(-1)
      inside is WebView -> null
      else -> false
    }
    val nth = touch.down(ev.x, ev.y, sideways)
    if (touch.owner == Owner.PAGE) return
    hold(true)
    if (inside is WebView) ask(inside, ev, nth)
  }

  /** The page says whether something under the finger scrolls sideways. Its answer may come after the direction is known. */
  private fun ask(web: WebView, ev: MotionEvent, asked: Int) {
    val x = ev.x / density
    val y = ev.y / density
    web.evaluateJavascript("!window.__cz||!window.__cz.sideways||window.__cz.sideways($x,$y)") {
      if (it == "false") change { touch.nothingSideways(asked) }
    }
  }

  private inline fun change(step: () -> Unit) {
    val before = touch.owner
    step()
    if (before == Owner.PAGE || touch.owner != Owner.PAGE) return
    hold(false)
    page()?.let(::showStart)
  }

  private fun hold(on: Boolean) = parent?.requestDisallowInterceptTouchEvent(on)

  private fun scroller(v: View): View? {
    if (v is WebView || v is HorizontalScrollView) return v
    if (v is ViewGroup) for (i in 0 until v.childCount) scroller(v.getChildAt(i))?.let { return it }
    return null
  }
}
