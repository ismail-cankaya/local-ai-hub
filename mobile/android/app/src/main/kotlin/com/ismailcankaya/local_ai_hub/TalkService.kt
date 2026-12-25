package com.ismailcankaya.local_ai_hub

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder

/** Sesli sohbet sürerken durur; ekran kapanınca Android'in mikrofonu kesmesini önler. */
class TalkService : Service() {
    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == STOP) {
            stopSelf()
            onStop?.invoke()
            return START_NOT_STICKY
        }
        val type = if (Build.VERSION.SDK_INT >= 30) ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE else 0
        startForeground(TALK_ID, Notifier(this).talking(), type)
        return START_NOT_STICKY
    }

    companion object {
        const val STOP = "stop"
        private const val TALK_ID = 3

        /** Bildirimdeki "Sohbeti bitir". */
        @Volatile var onStop: (() -> Unit)? = null

        fun start(context: Context) {
            context.startForegroundService(Intent(context, TalkService::class.java))
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, TalkService::class.java))
        }
    }
}
