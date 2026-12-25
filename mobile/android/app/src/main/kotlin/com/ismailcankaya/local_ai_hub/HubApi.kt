package com.ismailcankaya.local_ai_hub

import java.io.File
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import org.json.JSONObject

class Unpaired : IOException()

/** Arka planın kullandığı az sayıda istek; eşleşme bilgisini uygulamayla aynı kasadan okur. */
class HubApi(private val vault: Vault) {
    /** Yanıtı doğrudan dosyaya yazar; uygulama paketi belleğe sığmayabilir. */
    fun download(path: String, target: File) = open(path) { http ->
        http.readTimeout = 60_000
        if (http.responseCode != 200) throw IOException("kod ${http.responseCode}")
        target.parentFile!!.mkdirs()
        http.inputStream.use { input -> target.outputStream().use { input.copyTo(it) } }
        if (http.contentLengthLong >= 0 && http.contentLengthLong != target.length()) throw IOException("eksik indi")
    }

    private fun <T> open(path: String, use: (HttpURLConnection) -> T): T {
        val saved = JSONObject(vault.read("connection") ?: throw Unpaired())
        val http = URL("${saved.getString("base")}/api/v1$path").openConnection() as HttpURLConnection
        try {
            http.connectTimeout = 15_000
            http.instanceFollowRedirects = false // anahtar başka adrese gitmesin
            http.setRequestProperty("Cookie", "hub_device=${saved.getString("token")}")
            return use(http)
        } finally {
            http.disconnect()
        }
    }

    fun call(method: String, path: String, body: JSONObject? = null, seconds: Int = 20): JSONObject = open(path) { http ->
        http.requestMethod = method
        http.readTimeout = seconds * 1000
        if (body != null) {
            http.doOutput = true
            http.setRequestProperty("Content-Type", "application/json")
            http.outputStream.use { it.write(body.toString().toByteArray()) }
        }
        when (val code = http.responseCode) {
            in 200..299 -> JSONObject(http.inputStream.use { it.readBytes().decodeToString() })
            401 -> throw Unpaired()
            else -> throw IOException("kod $code")
        }
    }
}
