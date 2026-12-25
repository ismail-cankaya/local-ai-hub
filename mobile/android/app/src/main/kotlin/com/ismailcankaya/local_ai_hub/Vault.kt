package com.ismailcankaya.local_ai_hub

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Base64
import java.io.File
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * Şifreli kasa: her kayıt, anahtarı telefonun güvenli alanından çıkmayan AES-GCM ile ayrı dosyada durur.
 * Uygulama ve arka plan hizmeti aynı kasayı okur.
 */
class Vault(context: Context) {
    private val folder = File(context.noBackupFilesDir, "vault").apply { mkdirs() }

    fun read(key: String): String? = synchronized(LOCK) {
        val file = file(key)
        if (!file.exists()) return null
        try {
            val raw = file.readBytes()
            val cipher = Cipher.getInstance(CIPHER)
            cipher.init(Cipher.DECRYPT_MODE, secret(), GCMParameterSpec(128, raw, 0, IV))
            cipher.updateAAD(key.toByteArray())
            String(cipher.doFinal(raw, IV, raw.size - IV))
        } catch (_: java.security.GeneralSecurityException) {
            file.delete() // anahtar değişmiş ya da kayıt bozulmuş; kayıt artık okunamaz
            null
        }
    }

    fun write(key: String, value: String?): Unit = synchronized(LOCK) {
        val file = file(key)
        if (value == null) {
            file.delete()
            return
        }
        val cipher = Cipher.getInstance(CIPHER)
        cipher.init(Cipher.ENCRYPT_MODE, secret())
        cipher.updateAAD(key.toByteArray())
        val body = cipher.doFinal(value.toByteArray())
        val temporary = File(folder, "${file.name}.yeni")
        temporary.writeBytes(cipher.iv + body)
        check(temporary.renameTo(file)) { "kasaya yazılamadı" }
    }

    fun wipe() = synchronized(LOCK) {
        folder.listFiles()?.forEach { it.delete() }
        store().deleteEntry(ALIAS)
    }

    private fun file(key: String) = File(folder, Base64.encodeToString(key.toByteArray(), Base64.URL_SAFE or Base64.NO_WRAP or Base64.NO_PADDING))

    private fun store() = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    private fun secret(): SecretKey {
        (store().getKey(ALIAS, null) as? SecretKey)?.let { return it }
        val spec = KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).setKeySize(256).build()
        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").apply { init(spec) }.generateKey()
    }

    private companion object {
        val LOCK = Any() // uygulama ve hizmet ayrı nesneyle aynı dosyalara yazar
        const val ALIAS = "hub"
        const val CIPHER = "AES/GCM/NoPadding"
        const val IV = 12
    }
}
