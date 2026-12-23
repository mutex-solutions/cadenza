package dev.cadenza.share

import java.io.File
import java.io.IOException
import java.io.InputStream

/**
 * Copies a shared file to dest and returns its size. When fewer bytes came than the sharing app stated, or none
 * and it stated no size, it throws and leaves nothing behind: part of a file must not pass for the file.
 */
internal fun copyWhole(input: InputStream, dest: File, stated: Long?): Long {
  try {
    val size = dest.outputStream().use { input.copyTo(it) }
    if (size < (stated ?: 1)) throw IOException("read $size bytes of ${stated ?: "a file of unknown size"}")
    return size
  } catch (e: Exception) {
    dest.delete()
    throw e
  }
}
