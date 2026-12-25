package com.ismailcankaya.local_ai_hub

import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import org.json.JSONObject

class Unpaired : IOException()

/** Arka planın kullandığı az sayıda istek; eşleşme bilgisini uygulamayla aynı kasadan okur. */
class HubApi(private val vault: Vault) {
    fun call(method: String, path: String, body: JSONObject? = null, seconds: Int = 20): JSONObject {
        val saved = JSONObject(vault.read("connection") ?: throw Unpaired())
        val http = URL("${saved.getString("base")}/api/v1$path").openConnection() as HttpURLConnection
        try {
            http.requestMethod = method
            http.connectTimeout = 15_000
            http.readTimeout = seconds * 1000
            http.instanceFollowRedirects = false // anahtar başka adrese gitmesin
            http.setRequestProperty("Cookie", "hub_device=${saved.getString("token")}")
            if (body != null) {
                http.doOutput = true
                http.setRequestProperty("Content-Type", "application/json")
                http.outputStream.use { it.write(body.toString().toByteArray()) }
            }
            return when (val code = http.responseCode) {
                in 200..299 -> JSONObject(http.inputStream.use { it.readBytes().decodeToString() })
                401 -> throw Unpaired()
                else -> throw IOException("kod $code")
            }
        } finally {
            http.disconnect()
        }
    }
}
