package com.ismailcankaya.local_ai_hub

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.RemoteInput
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.drawable.Icon
import android.net.Uri
import android.os.Build
import org.json.JSONObject

/** Yeni haberleri sorar ve gösterir. Kaldığı yer kasadadır; aynı haber iki kez gösterilmez (ADR-0022). */
class Notifier(private val context: Context) {
    private val vault = Vault(context)
    private val api = HubApi(vault)
    private val manager = context.getSystemService(NotificationManager::class.java)

    init {
        manager.createNotificationChannel(NotificationChannel(RESULTS, context.getString(R.string.channel_results), NotificationManager.IMPORTANCE_DEFAULT))
        manager.createNotificationChannel(NotificationChannel(WORKING, context.getString(R.string.channel_working), NotificationManager.IMPORTANCE_LOW))
    }

    /** @return bilgisayarda süren iş var mı */
    fun check(wait: Int): Boolean = synchronized(LOCK) {
        val after = vault.read(LAST)
        val reply = try {
            api.call("GET", "/notifications?wait=$wait${if (after == null) "" else "&after=$after"}", seconds = wait + 20)
        } catch (e: Unpaired) {
            forget()
            throw e
        }
        if (vault.read("connection") == null) throw Unpaired() // beklerken eşleşme kaldırıldı
        val list = reply.getJSONArray("notifications")
        // Uygulama ekrandaysa kullanıcı cevabı zaten görüyor.
        if (!MainActivity.visible) for (i in 0 until list.length()) show(list.getJSONObject(i))
        vault.write(LAST, reply.getLong("last").toString())
        reply.getBoolean("running")
    }

    /** Eşleşme kaldırılmış: telefonda bir şey kalmaz. */
    fun forget() {
        vault.wipe()
        manager.cancelAll()
        CheckJob.schedule(context, false)
    }

    fun reply(chatId: String, model: String, text: String) {
        api.call("POST", "/chats/${Uri.encode(chatId)}/messages", JSONObject().put("content", text).put("model", model).put("notify", true))
        // Android, cevap yazılan bildirimi güncellenene kadar kaldırtmaz.
        manager.notify(
            chatId, RESULT_ID,
            Notification.Builder(context, WORKING).setSmallIcon(R.drawable.ic_notification).setColor(COLOR)
                .setContentTitle(context.getString(R.string.reply_sent)).setTimeoutAfter(3000).build(),
        )
    }

    private fun title(status: String) = context.getString(
        when (status) {
            "failed" -> R.string.answer_failed
            "waiting" -> R.string.answer_waiting
            else -> R.string.answer_ready
        },
    )

    private fun show(n: JSONObject) {
        if (!allowed(context)) return
        val chatId = n.getString("chatId")
        val status = title(n.getString("status"))
        val body = n.getString("body").replace(Regex("[*`#]+"), "").ifBlank { status }
        val open = Intent(context, MainActivity::class.java).setAction("chat").setData(Uri.parse("hub:chat/$chatId")).putExtra("chat", chatId)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
        val answer = Intent(context, HubService::class.java).setAction("reply").setData(Uri.parse("hub:reply/$chatId")).putExtra("chat", chatId).putExtra("model", n.getString("model"))
        // Yazılan metin niyete eklendiğinden değiştirilebilir olmalı; hedefi açıkça bu uygulamadır.
        val sender = PendingIntent.getForegroundService(context, 0, answer, PendingIntent.FLAG_UPDATE_CURRENT or if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0)
        val label = context.getString(R.string.reply)
        val action = Notification.Action.Builder(Icon.createWithResource(context, R.drawable.ic_notification), label, sender)
            .addRemoteInput(RemoteInput.Builder(REPLY).setLabel(label).build()).setAllowGeneratedReplies(false).build()
        manager.notify(
            chatId, RESULT_ID,
            Notification.Builder(context, RESULTS)
                .setSmallIcon(R.drawable.ic_notification).setColor(COLOR)
                .setContentTitle(n.getString("title")).setContentText(body).setStyle(Notification.BigTextStyle().bigText(body))
                .setContentIntent(PendingIntent.getActivity(context, 0, open, PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE))
                .setAutoCancel(true).setWhen(n.getLong("createdAt")).setShowWhen(true)
                .setVisibility(Notification.VISIBILITY_PRIVATE)
                .setPublicVersion(Notification.Builder(context, RESULTS).setSmallIcon(R.drawable.ic_notification).setColor(COLOR).setContentTitle(status).build())
                .addAction(action).build(),
        )
    }

    fun seen(chatId: String) = manager.cancel(chatId, RESULT_ID)

    /** Gönderilemeyen cevabın metni kaybolmasın: bildirim yazılanı gösterir. */
    fun replyFailed(chatId: String, text: String) = manager.notify(
        chatId, RESULT_ID,
        Notification.Builder(context, RESULTS).setSmallIcon(R.drawable.ic_notification).setColor(COLOR)
            .setContentTitle(context.getString(R.string.reply_failed)).setContentText(text).setStyle(Notification.BigTextStyle().bigText(text))
            .setVisibility(Notification.VISIBILITY_PRIVATE).build(),
    )

    fun talking(): Notification {
        val stop = PendingIntent.getService(context, 1, Intent(context, TalkService::class.java).setAction(TalkService.STOP), PendingIntent.FLAG_IMMUTABLE)
        return Notification.Builder(context, WORKING).setSmallIcon(R.drawable.ic_notification).setColor(COLOR)
            .setContentTitle(context.getString(R.string.talking)).setOngoing(true)
            .setContentIntent(PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE))
            .addAction(Notification.Action.Builder(null as Icon?, context.getString(R.string.talk_stop), stop).build()).build()
    }

    fun working(): Notification = Notification.Builder(context, WORKING).setSmallIcon(R.drawable.ic_notification).setColor(COLOR)
        .setContentTitle(context.getString(R.string.working)).setOngoing(true)
        .setContentIntent(PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)).build()

    companion object {
        const val REPLY = "reply"
        private const val RESULTS = "results"
        private const val WORKING = "working"
        private const val LAST = "notified"
        private const val RESULT_ID = 1
        private const val COLOR = 0xFF1B2F7D.toInt()
        private val LOCK = Any()

        fun allowed(context: Context) = Build.VERSION.SDK_INT < 33 || context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
    }
}
