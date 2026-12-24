package dev.cadenza.share

import android.content.ContentResolver
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Parcelable
import android.provider.OpenableColumns
import android.util.Log
import androidx.core.content.IntentCompat
import java.io.File
import java.io.IOException
import java.util.UUID

private const val KEEP_MS = 24 * 60 * 60 * 1000L

/**
 * Reads a share. Its files come through the content links the sharing app granted: the path behind such a link is
 * another app's, which this app may not open.
 */
internal class ShareReader(private val context: Context) {
  private val resolver: ContentResolver = context.contentResolver

  fun read(intent: Intent): Map<String, Any?> {
    val uris = streams(intent)
    val root = File(context.cacheDir, "shared-in")
    // Copies of earlier shares go once no upload can still be reading them.
    root.listFiles()?.filter { it.lastModified() < System.currentTimeMillis() - KEEP_MS }?.forEach { it.deleteRecursively() }
    val dir = File(root, UUID.randomUUID().toString())
    return mapOf(
      "type" to intent.type,
      "text" to intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString(),
      "files" to uris.mapIndexed { i, uri -> file(uri, File(dir, "$i")) },
    )
  }

  private fun streams(intent: Intent): List<Uri> {
    if (intent.action == Intent.ACTION_SEND_MULTIPLE) {
      return IntentCompat.getParcelableArrayListExtra(intent, Intent.EXTRA_STREAM, Parcelable::class.java).orEmpty().filterIsInstance<Uri>()
    }
    return listOfNotNull(IntentCompat.getParcelableExtra(intent, Intent.EXTRA_STREAM, Parcelable::class.java) as? Uri)
  }

  /** The copy is named by its number: the file's own name can hold anything, and goes beside it. */
  private fun file(uri: Uri, dest: File): Map<String, Any?> {
    val (name, stated) = details(uri)
    val size = try {
      // A file:// link could name this app's own private files.
      if (uri.scheme != ContentResolver.SCHEME_CONTENT) throw IOException("not a content link")
      dest.parentFile?.mkdirs()
      val input = resolver.openInputStream(uri) ?: throw IOException("the sharing app gave no file")
      input.use { copyWhole(it, dest, stated) }
    } catch (e: Exception) {
      Log.w("CadenzaShare", "Could not read a shared file", e)
      null
    }
    return mapOf(
      "path" to if (size == null) null else dest.path,
      "fileName" to name,
      "mimeType" to runCatching { resolver.getType(uri) }.getOrNull(),
      "size" to size?.toDouble(),
      "unreadable" to (size == null),
    )
  }

  /** The file's name and size as the sharing app states them; either can be missing. */
  private fun details(uri: Uri): Pair<String?, Long?> = try {
    resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { c ->
      if (!c.moveToFirst()) return@use null
      val name = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
      val size = c.getColumnIndex(OpenableColumns.SIZE)
      Pair(
        if (name < 0) null else c.getString(name),
        if (size < 0 || c.isNull(size)) null else c.getLong(size),
      )
    }
  } catch (e: Exception) {
    Log.w("CadenzaShare", "Could not read a shared file's name", e)
    null
  } ?: Pair(null, null)
}
