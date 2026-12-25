package com.ismailcankaya.local_ai_hub

import android.app.RemoteInput
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.IBinder
import java.io.IOException
import java.util.concurrent.atomic.AtomicInteger
import kotlin.concurrent.thread
import kotlin.math.min

/** Bilgisayarda iş sürdükçe haberini bekler, iş bitince kendini kapatır. */
class HubService : Service() {
    @Volatile private var stopped = false
    private var worker: Thread? = null
    private val sending = AtomicInteger()
    private lateinit var notifier: Notifier

    override fun onCreate() {
        super.onCreate()
        notifier = Notifier(this)
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        startForeground(WORKING_ID, notifier.working(), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        val text = intent?.let(RemoteInput::getResultsFromIntent)?.getCharSequence(Notifier.REPLY)?.toString()?.trim()
        if (intent?.action == "reply" && !text.isNullOrEmpty()) send(intent.getStringExtra("chat")!!, intent.getStringExtra("model")!!, text) else follow()
        return START_NOT_STICKY
    }

    private fun send(chatId: String, model: String, text: String) {
        sending.incrementAndGet()
        thread {
            try {
                notifier.reply(chatId, model, text)
            } catch (_: IOException) {
                notifier.replyFailed(chatId, text)
            }
            mainExecutor.execute {
                sending.decrementAndGet()
                follow()
            }
        }
    }

    private fun follow() {
        if (stopped || worker != null) return
        worker = thread {
            var failures = 0
            while (!stopped) {
                val again = try {
                    failures = 0
                    notifier.check(WAIT)
                } catch (_: Unpaired) {
                    false
                } catch (_: IOException) {
                    // Yaklaşık yarım saat ulaşılamazsa bırakır; sonrasını 15 dakikalık denetim yakalar.
                    failures++
                    if (failures <= 60) runCatching { Thread.sleep(min(30_000L, 1000L shl min(failures, 5))) }
                    failures <= 60
                }
                if (!again) break
            }
            mainExecutor.execute {
                worker = null
                if (sending.get() == 0) stopSelf()
            }
        }
    }

    /** Android günde altı saatten uzun arka plan işine izin vermez. */
    override fun onTimeout(startId: Int, fgsType: Int) = stopSelf()

    override fun onDestroy() {
        stopped = true
        worker?.interrupt()
        super.onDestroy()
    }

    companion object {
        private const val WORKING_ID = 2
        private const val WAIT = 45

        fun start(context: Context) {
            context.startForegroundService(Intent(context, HubService::class.java))
        }
    }
}
