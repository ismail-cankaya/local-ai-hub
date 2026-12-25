package com.ismailcankaya.local_ai_hub

import android.content.Intent
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine

class MainActivity : FlutterActivity() {
    private lateinit var device: DeviceChannel

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        device = DeviceChannel(this, flutterEngine.dartExecutor.binaryMessenger)
    }

    @Deprecated("Flutter'ın etkinliği sonucu bu yolla verir")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        device.onResult(requestCode, resultCode, data)
    }
}
