package dev.cadenza.sideways

import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition

class CadenzaSidewaysModule : Module() {
  override fun definition() = ModuleDefinition {
    Name("CadenzaSideways")

    View(SidewaysView::class) {
      Prop("edge") { view: SidewaysView, dp: Float -> view.edge = dp }
    }
  }
}
