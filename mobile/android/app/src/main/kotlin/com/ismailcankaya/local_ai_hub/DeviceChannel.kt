package com.ismailcankaya.local_ai_hub

import android.Manifest
import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.ImageDecoder
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.MediaStore
import android.provider.OpenableColumns
import androidx.core.content.FileProvider
import io.flutter.plugin.common.BinaryMessenger
import io.flutter.plugin.common.MethodChannel
import java.io.ByteArrayOutputStream
import java.io.File
import java.util.concurrent.Executors
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt
import kotlin.math.sqrt

/** lib/device.dart'ın karşılığı. Disk ve görsel işleri ana iş parçacığını bekletmez. */
class DeviceChannel(private val activity: Activity, messenger: BinaryMessenger) {
    private val vault = Vault(activity)
    private val worker = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())
    private var waiting: MethodChannel.Result? = null
    private var nothing: Any = emptyList<Any>() // vazgeçilince bekleyene dönecek değer
    private var saving: ByteArray? = null
    private val photo = File(activity.cacheDir, "camera/photo.jpg")

    private val channel = MethodChannel(messenger, "hub/device")
    private var incoming: (() -> Map<String, Any>)? = null

    private val recorder = Recorder()
    private val player = Player(activity)
    private val speaker = Executors.newSingleThreadExecutor()
    private var asking: MethodChannel.Result? = null
    private var onAllowed: (MethodChannel.Result) -> Unit = ::record
    private var listener: Listener? = null

    init {
        channel.setMethodCallHandler { call, result ->
            when (call.method) {
                "read" -> run(result) { vault.read(call.argument("key")!!) }
                "write" -> run(result) { vault.write(call.argument("key")!!, call.argument("value")); null }
                "wipe" -> run(result) {
                    activity.stopService(Intent(activity, HubService::class.java))
                    Notifier(activity).forget()
                    null
                }
                "name" -> result.success("${Build.MANUFACTURER.replaceFirstChar { it.uppercase() }} ${Build.MODEL}")
                "pick" -> start(result, PICK, Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*").putExtra(Intent.EXTRA_ALLOW_MULTIPLE, true))
                "save" -> {
                    val bytes: ByteArray = call.argument("bytes")!!
                    start(result, SAVE, Intent(Intent.ACTION_CREATE_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType(call.argument("type")).putExtra(Intent.EXTRA_TITLE, call.argument<String>("name")), false)
                    if (waiting === result) saving = bytes
                }
                "photo" -> {
                    photo.parentFile!!.mkdirs()
                    val target = FileProvider.getUriForFile(activity, "${activity.packageName}.files", photo)
                    start(result, PHOTO, Intent(MediaStore.ACTION_IMAGE_CAPTURE).putExtra(MediaStore.EXTRA_OUTPUT, target).addFlags(Intent.FLAG_GRANT_WRITE_URI_PERMISSION))
                }
                "incoming" -> {
                    val request = incoming
                    incoming = null
                    run(result) { request?.invoke() }
                }
                "record" -> withMicrophone(result, ::record)
                "listen" -> withMicrophone(result, ::listen)
                "deafen" -> {
                    deafen()
                    result.success(null)
                }
                "hold" -> {
                    player.held = call.argument<Boolean>("on")!!
                    result.success(null)
                }
                "recorded" -> run(result) { recorder.finish() }
                "discard" -> run(result) { recorder.cancel(); null }
                "play" -> {
                    val wav = call.arguments as ByteArray
                    speaker.execute {
                        val out = runCatching { player.play(wav) }
                        main.post { out.fold(result::success) { result.error("device", it.javaClass.simpleName, null) } }
                    }
                }
                "silence" -> {
                    player.stop()
                    result.success(null)
                }
                "watch" -> {
                    // Android arka plandayken hizmet açtırmaz; o durumda 15 dakikalık denetim yakalar.
                    if (MainActivity.visible) HubService.start(activity)
                    if (!Notifier.allowed(activity)) activity.requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), 43)
                    result.success(null)
                }
                "seen" -> {
                    Notifier(activity).seen(call.argument("chat")!!)
                    result.success(null)
                }
                "background" -> {
                    CheckJob.schedule(activity, call.argument<Boolean>("on")!!)
                    result.success(null)
                }
                "version" -> result.success(activity.packageManager.getPackageInfo(activity.packageName, 0).versionName)
                "install" -> speaker.execute {
                    // Android paketi yalnızca aynı anahtarla imzalıysa kurar ve son onayı kendisi sorar.
                    val out = runCatching {
                        val apk = File(activity.cacheDir, "update/app.apk")
                        HubApi(vault).download("/app/file", apk)
                        val uri = FileProvider.getUriForFile(activity, "${activity.packageName}.files", apk)
                        activity.startActivity(Intent(Intent.ACTION_VIEW).setDataAndType(uri, "application/vnd.android.package-archive").addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION))
                    }
                    main.post { out.fold({ result.success(null) }) { result.error("device", it.javaClass.simpleName, null) } }
                }
                "open" -> {
                    val uri = Uri.parse(call.argument("url"))
                    if (uri.scheme == "https" || uri.scheme == "http") runCatching { activity.startActivity(Intent(Intent.ACTION_VIEW, uri)) }
                    result.success(null)
                }
                else -> result.notImplemented()
            }
        }
    }

    private fun withMicrophone(result: MethodChannel.Result, action: (MethodChannel.Result) -> Unit) {
        if (activity.checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED) return action(result)
        asking?.success(false)
        asking = result
        onAllowed = action
        activity.requestPermissions(arrayOf(Manifest.permission.RECORD_AUDIO), MICROPHONE)
    }

    /** Sesli sohbet: duyulanı arayüze sürekli yollar. */
    private fun listen(result: MethodChannel.Result) {
        deafen()
        TalkService.onStop = { main.post { channel.invokeMethod("hangup", null) } }
        result.success(runCatching {
            TalkService.start(activity)
            listener = Listener { sound -> main.post { if (listener != null) channel.invokeMethod("sound", sound) } }
        }.onFailure { deafen() }.isSuccess)
    }

    private fun deafen() {
        val open = listener
        listener = null
        TalkService.onStop = null
        if (open != null) worker.execute { open.close() }
        TalkService.stop(activity)
    }

    /** Uygulama kapatıldı: mikrofon ve ses açık kalmaz. */
    fun closed() {
        deafen()
        player.stop()
    }

    /** Mikrofon açıldıysa true döner. */
    private fun record(result: MethodChannel.Result) = run(result) { runCatching { recorder.start() }.isSuccess }

    fun onPermission(code: Int, granted: Boolean) {
        if (code != MICROPHONE) return
        val result = asking ?: return
        asking = null
        if (granted) onAllowed(result) else result.success(false)
    }

    /** Uygulama ekrandan gidince mikrofon bırakılır, o ana kadarki kayıt kalır. */
    fun left() = worker.execute { recorder.pause() }

    /** Bildirimden gelen istek; uygulama hazır olunca okur, açıksa hemen haber verilir. */
    fun arrived(intent: Intent) {
        incoming = when (intent.action) {
            "chat" -> intent.getStringExtra("chat")?.let { chat -> { mapOf("chat" to chat) } } ?: return
            "ask", "camera" -> intent.action!!.let { action -> { mapOf(action to true) } }
            Intent.ACTION_SEND, Intent.ACTION_SEND_MULTIPLE -> shared(intent)
            else -> return
        }
        channel.invokeMethod("incoming", null)
    }

    /** Başka uygulamanın paylaştığı metin ve dosyalar; dosyalar arayüz isteyince okunur. */
    private fun shared(intent: Intent): () -> Map<String, Any> {
        val title = intent.getStringExtra(Intent.EXTRA_SUBJECT).orEmpty().trim()
        val body = intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString().orEmpty().trim()
        val clip = intent.clipData
        val uris = (0 until (clip?.itemCount ?: 0)).mapNotNull { clip!!.getItemAt(it).uri }.take(MAX_SHARED)
        return {
            mapOf(
                "text" to if (title.isEmpty() || title in body) body else "$title\n$body".trim(),
                // Başka uygulama bu uygulamanın kendi dosyalarını göstertemez.
                "files" to uris.filter { it.scheme == "content" && it.authority?.startsWith(activity.packageName) != true }.mapNotNull { runCatching { load(it) }.getOrNull() },
            )
        }
    }

    private fun run(result: MethodChannel.Result, work: () -> Any?) = worker.execute {
        val out = runCatching(work)
        main.post { out.fold(result::success) { result.error("device", it.javaClass.simpleName, null) } }
    }

    private fun start(result: MethodChannel.Result, code: Int, intent: Intent, empty: Any = emptyList<Any>()) {
        waiting?.success(nothing)
        waiting = result
        nothing = empty
        saving = null
        try {
            @Suppress("DEPRECATION")
            activity.startActivityForResult(intent, code)
        } catch (_: ActivityNotFoundException) {
            waiting = null
            result.success(empty)
        }
    }

    fun onResult(code: Int, status: Int, data: Intent?) {
        if (code != PICK && code != PHOTO && code != SAVE) return
        val result = waiting ?: return
        waiting = null
        val bytes = saving
        saving = null
        if (status != Activity.RESULT_OK) return result.success(nothing)
        if (code == SAVE) {
            val target = data?.data
            if (target == null || bytes == null) return result.success(false)
            return run(result) {
                activity.contentResolver.openOutputStream(target, "wt")!!.use { it.write(bytes) }
                true
            }
        }
        val clip = data?.clipData
        val uris = when {
            code == PHOTO -> listOf(Uri.fromFile(photo))
            clip != null -> (0 until clip.itemCount).map { clip.getItemAt(it).uri }
            else -> listOfNotNull(data?.data)
        }
        run(result) { uris.map(::load) }
    }

    /** Dosyayı okur; görselse küçültür. */
    fun load(uri: Uri): Map<String, Any> {
        val resolver = activity.contentResolver
        val type = if (uri.scheme == "file") "image/jpeg" else resolver.getType(uri) ?: "application/octet-stream"
        if (type.startsWith("image/")) return mapOf("name" to "foto.jpg", "type" to "image/jpeg", "bytes" to shrink(uri))
        val name = resolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { if (it.moveToFirst()) it.getString(0) else null } ?: "dosya"
        if (type.startsWith("audio/") || type.startsWith("video/")) {
            val decoded = runCatching { decodeAudio(activity, uri) }
            return mapOf("name" to name, "type" to if (decoded.exceptionOrNull() is TooLong) "audio/long" else "audio/wav", "bytes" to decoded.getOrDefault(ByteArray(0)))
        }
        // Sınırın bir fazlası okunur; uygulama büyük dosyayı reddeder, bellek dolmaz.
        val bytes = resolver.openInputStream(uri)!!.use { input ->
            val out = ByteArrayOutputStream()
            val buffer = ByteArray(1 shl 16)
            while (out.size() <= MAX_BYTES) {
                val n = input.read(buffer)
                if (n < 0) break
                out.write(buffer, 0, n)
            }
            out.toByteArray()
        }
        return mapOf("name" to name, "type" to type, "bytes" to bytes)
    }

    /** Yönü düzeltip küçültür ve JPEG yapar; konum gibi gömülü bilgiler yazılmaz. */
    private fun shrink(uri: Uri): ByteArray {
        val bitmap = ImageDecoder.decodeBitmap(ImageDecoder.createSource(activity.contentResolver, uri)) { decoder, info, _ ->
            val (w, h) = info.size.width to info.size.height
            val scale = min(1.0, min(sqrt(MAX_PIXELS / (w.toDouble() * h)), MAX_SIDE / max(w, h)))
            decoder.setTargetSize(max(1, (w * scale).roundToInt()), max(1, (h * scale).roundToInt()))
            decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
        }
        val out = ByteArrayOutputStream()
        bitmap.compress(Bitmap.CompressFormat.JPEG, 90, out)
        bitmap.recycle()
        return out.toByteArray()
    }

    private companion object {
        const val PICK = 41
        const val SAVE = 45
        const val MICROPHONE = 44
        const val MAX_SHARED = 9 // 5 dosya, 4 görsel
        const val PHOTO = 42
        const val MAX_BYTES = 25 * 1024 * 1024
        const val MAX_PIXELS = 1_600_000.0
        const val MAX_SIDE = 4000.0
    }
}
