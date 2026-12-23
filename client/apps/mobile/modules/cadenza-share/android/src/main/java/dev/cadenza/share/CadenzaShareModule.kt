package dev.cadenza.share

import expo.modules.kotlin.exception.Exceptions
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

/** Gives JavaScript what other apps share into Cadenza, once each. */
class CadenzaShareModule : Module() {
  private val arrived: () -> Unit = { sendEvent("onShare", emptyMap<String, Any>()) }

  override fun definition() = ModuleDefinition {
    Name("CadenzaShare")
    Events("onShare")

    OnCreate { SharedIntents.onArrive = arrived }
    OnDestroy { if (SharedIntents.onArrive === arrived) SharedIntents.onArrive = null }

    // Copies the files, off the main thread.
    AsyncFunction("take") {
      val context = appContext.reactContext ?: throw Exceptions.ReactContextLost()
      SharedIntents.take()?.let { ShareReader(context).read(it) }
    }
  }
}
