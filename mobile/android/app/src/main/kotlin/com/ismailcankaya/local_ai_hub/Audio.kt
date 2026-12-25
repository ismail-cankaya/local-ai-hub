package com.ismailcankaya.local_ai_hub

import android.annotation.SuppressLint
import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.AudioTrack
import android.media.MediaCodec
import android.media.MediaExtractor
import android.media.MediaFormat
import android.media.MediaRecorder
import android.net.Uri
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.ByteOrder
import kotlin.concurrent.thread

private const val RATE = 16000
private const val MAX_SAMPLES = RATE * 60 * 30 // yarım saat

/** 16 kHz tek kanal 16 bit ses biriktirir ve WAV olarak verir. */
class Wav {
    private val out = ByteArrayOutputStream()
    val samples get() = out.size() / 2

    fun add(bytes: ByteArray, length: Int) = out.write(bytes, 0, length)

    fun add(sample: Int) {
        out.write(sample and 0xff)
        out.write(sample shr 8 and 0xff)
    }

    fun bytes(): ByteArray {
        val size = out.size()
        return ByteBuffer.allocate(44 + size).order(ByteOrder.LITTLE_ENDIAN)
            .put("RIFF".toByteArray()).putInt(36 + size).put("WAVEfmt ".toByteArray())
            .putInt(16).putShort(1).putShort(1).putInt(RATE).putInt(RATE * 2).putShort(2).putShort(16)
            .put("data".toByteArray()).putInt(size).put(out.toByteArray()).array()
    }
}

/** Mikrofon kaydı. İzin denetimi çağırandadır. */
class Recorder {
    private var source: AudioRecord? = null
    private var reader: Thread? = null
    private var wav = Wav()

    @SuppressLint("MissingPermission")
    fun start() {
        pause()
        val size = maxOf(AudioRecord.getMinBufferSize(RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT), RATE)
        val record = AudioRecord(MediaRecorder.AudioSource.VOICE_RECOGNITION, RATE, AudioFormat.CHANNEL_IN_MONO, AudioFormat.ENCODING_PCM_16BIT, size)
        if (record.state != AudioRecord.STATE_INITIALIZED) {
            record.release()
            throw IOException("mikrofon açılamadı")
        }
        val into = Wav()
        wav = into
        source = record
        record.startRecording()
        reader = thread {
            val buffer = ByteArray(RATE / 5)
            while (into.samples < MAX_SAMPLES) {
                val n = record.read(buffer, 0, buffer.size)
                if (n <= 0) break
                into.add(buffer, n)
            }
        }
    }

    /** Mikrofonu bırakır; o ana kadarki kayıt durur. */
    fun pause() {
        val record = source ?: return
        source = null
        runCatching { record.stop() }
        reader?.join(2000)
        record.release()
    }

    fun finish(): ByteArray {
        pause()
        if (wav.samples == 0) throw IOException("kayıt boş")
        return wav.bytes().also { wav = Wav() }
    }

    fun cancel() {
        pause()
        wav = Wav()
    }
}

/** Telefonun açabildiği her ses ya da video dosyasının sesini WAV yapar. */
fun decodeAudio(context: Context, uri: Uri): ByteArray {
    val extractor = MediaExtractor()
    var codec: MediaCodec? = null
    try {
        extractor.setDataSource(context, uri, null)
        val track = (0 until extractor.trackCount).firstOrNull { extractor.getTrackFormat(it).getString(MediaFormat.KEY_MIME)!!.startsWith("audio/") } ?: throw IOException("ses yok")
        extractor.selectTrack(track)
        val format = extractor.getTrackFormat(track)
        val decoder = MediaCodec.createDecoderByType(format.getString(MediaFormat.KEY_MIME)!!)
        codec = decoder
        decoder.configure(format, null, null, 0)
        decoder.start()
        val wav = Wav()
        var resampler = Resampler(format.getInteger(MediaFormat.KEY_SAMPLE_RATE), format.getInteger(MediaFormat.KEY_CHANNEL_COUNT), wav)
        val info = MediaCodec.BufferInfo()
        var fed = false
        while (true) {
            if (!fed) {
                val i = decoder.dequeueInputBuffer(10_000)
                if (i >= 0) {
                    val n = extractor.readSampleData(decoder.getInputBuffer(i)!!, 0)
                    fed = n < 0
                    decoder.queueInputBuffer(i, 0, maxOf(n, 0), extractor.sampleTime.coerceAtLeast(0), if (fed) MediaCodec.BUFFER_FLAG_END_OF_STREAM else 0)
                    extractor.advance()
                }
            }
            val o = decoder.dequeueOutputBuffer(info, 10_000)
            if (o == MediaCodec.INFO_OUTPUT_FORMAT_CHANGED) {
                val real = decoder.outputFormat
                resampler = Resampler(real.getInteger(MediaFormat.KEY_SAMPLE_RATE), real.getInteger(MediaFormat.KEY_CHANNEL_COUNT), wav)
            } else if (o >= 0) {
                val buffer = decoder.getOutputBuffer(o)!!
                buffer.position(info.offset).limit(info.offset + info.size)
                resampler.add(buffer.order(ByteOrder.LITTLE_ENDIAN))
                decoder.releaseOutputBuffer(o, false)
                if (wav.samples > MAX_SAMPLES) throw TooLong()
                if (info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM != 0) break
            }
        }
        if (wav.samples == 0) throw IOException("ses boş")
        return wav.bytes()
    } finally {
        codec?.release()
        extractor.release()
    }
}

class TooLong : IOException("ses çok uzun")

/** Kanalları birleştirir; 16 kHz'e inerken aradaki örneklerin ortalamasını alır. */
class Resampler(private val rate: Int, private val channels: Int, private val out: Wav) {
    private var sum = 0L
    private var count = 0
    private var phase = 0

    fun add(pcm: ByteBuffer) {
        val shorts = pcm.asShortBuffer()
        while (shorts.remaining() >= channels) {
            var mixed = 0
            repeat(channels) { mixed += shorts.get() }
            sum += mixed / channels
            count++
            phase += RATE
            if (phase < rate) continue
            val sample = (sum / count).toInt()
            while (phase >= rate) {
                out.add(sample)
                phase -= rate
            }
            sum = 0
            count = 0
        }
    }
}

/** WAV çalar. play bitene ya da stop çağrılana kadar bekler; kesildiyse false döner. */
class Player(context: Context) {
    private val manager = context.getSystemService(AudioManager::class.java)
    private val attributes = AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_ASSISTANT).setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build()
    private val focus = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK).setAudioAttributes(attributes)
        .setOnAudioFocusChangeListener { if (it == AudioManager.AUDIOFOCUS_LOSS || it == AudioManager.AUDIOFOCUS_LOSS_TRANSIENT) stop() }.build()

    @Volatile private var turn = 0

    fun stop() {
        turn++
    }

    fun play(wav: ByteArray): Boolean {
        val mine = turn
        val head = ByteBuffer.wrap(wav).order(ByteOrder.LITTLE_ENDIAN)
        if (wav.size < 46 || head.getShort(22).toInt() != 1 || head.getShort(34).toInt() != 16) throw IOException("beklenmeyen ses biçimi")
        val rate = head.getInt(24)
        val format = AudioFormat.Builder().setSampleRate(rate).setEncoding(AudioFormat.ENCODING_PCM_16BIT).setChannelMask(AudioFormat.CHANNEL_OUT_MONO).build()
        val size = maxOf(AudioTrack.getMinBufferSize(rate, AudioFormat.CHANNEL_OUT_MONO, AudioFormat.ENCODING_PCM_16BIT), rate / 2 * 2)
        val track = AudioTrack(attributes, format, size, AudioTrack.MODE_STREAM, AudioManager.AUDIO_SESSION_ID_GENERATE)
        manager.requestAudioFocus(focus)
        try {
            track.play()
            var at = 44
            while (at < wav.size && mine == turn) at += track.write(wav, at, minOf(rate / 5 / 2 * 2, wav.size - at)).also { if (it < 0) throw IOException("ses yazılamadı") }
            track.stop() // tampondaki son parça çalınır
            val frames = (wav.size - 44) / 2
            val limit = System.nanoTime() + 2_000_000_000
            while (mine == turn && track.playbackHeadPosition < frames && System.nanoTime() < limit) Thread.sleep(20)
            if (mine != turn) track.flush()
            return mine == turn
        } finally {
            track.release()
            manager.abandonAudioFocusRequest(focus)
        }
    }
}
