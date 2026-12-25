package com.ismailcankaya.local_ai_hub

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import java.io.IOException
import kotlin.concurrent.thread

/** Süren iş yokken 15 dakikada bir tek istek yapar; bilgisayardan başlatılan işlerin haberini getirir. */
class CheckJob : JobService() {
    override fun onStartJob(params: JobParameters): Boolean {
        thread {
            try {
                Notifier(this).check(0)
            } catch (_: IOException) {
                // Bir sonraki sefere bakılır.
            }
            jobFinished(params, false)
        }
        return true
    }

    override fun onStopJob(params: JobParameters) = false

    companion object {
        private const val ID = 1

        fun schedule(context: Context, on: Boolean) {
            val jobs = context.getSystemService(JobScheduler::class.java)
            if (!on) return jobs.cancel(ID)
            if (jobs.getPendingJob(ID) != null) return
            jobs.schedule(
                JobInfo.Builder(ID, ComponentName(context, CheckJob::class.java)).setPeriodic(15 * 60_000L)
                    .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPersisted(true).build(),
            )
        }
    }
}
