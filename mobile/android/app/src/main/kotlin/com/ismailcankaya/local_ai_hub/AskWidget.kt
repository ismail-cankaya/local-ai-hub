package com.ismailcankaya.local_ai_hub

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.widget.RemoteViews

/** Ana ekran bileşeni: yazıya dokununca yeni soru, simgeye dokununca kamera açılır. İçerik göstermez. */
class AskWidget : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        fun open(action: String) = PendingIntent.getActivity(
            context, 0,
            Intent(context, MainActivity::class.java).setAction(action).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP),
            PendingIntent.FLAG_IMMUTABLE,
        )
        val views = RemoteViews(context.packageName, R.layout.ask_widget)
        views.setOnClickPendingIntent(R.id.ask, open("ask"))
        views.setOnClickPendingIntent(R.id.camera, open("camera"))
        manager.updateAppWidget(ids, views)
    }
}
