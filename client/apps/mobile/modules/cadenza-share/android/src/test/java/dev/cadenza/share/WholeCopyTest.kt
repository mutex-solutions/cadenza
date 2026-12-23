package dev.cadenza.share

import java.io.File
import java.io.IOException
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class WholeCopyTest {
  @get:Rule val folder = TemporaryFolder()
  private val bytes = "Kế hoạch".toByteArray()

  private fun dest() = File(folder.root, "0")

  @Test fun copiesTheFileAndGivesItsSize() {
    for (stated in listOf(null, bytes.size.toLong(), 1L)) {
      assertEquals(bytes.size.toLong(), copyWhole(bytes.inputStream(), dest(), stated))
      assertArrayEquals(bytes, dest().readBytes())
    }
  }

  @Test fun refusesAShorterFileAndLeavesNothing() {
    assertThrows(IOException::class.java) { copyWhole(bytes.inputStream(), dest(), bytes.size + 1L) }
    assertFalse(dest().exists())
  }

  @Test fun refusesNoBytesUnlessTheFileIsEmpty() {
    assertThrows(IOException::class.java) { copyWhole(ByteArray(0).inputStream(), dest(), null) }
    assertFalse(dest().exists())
    assertEquals(0L, copyWhole(ByteArray(0).inputStream(), dest(), 0))
  }
}
