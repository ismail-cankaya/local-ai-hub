import en from './locales/en.json'
import tr from './locales/tr.json'

export type Key = keyof typeof tr

/** Dil bu tarayıcıda saklanır; cevapların dili sorudan gelir. */
const saved = 'hub-language'
export const languages = { tr: 'Türkçe', en: 'English' }
export const language: keyof typeof languages = localStorage.getItem(saved) === 'en' ? 'en' : 'tr'
export const locale = language === 'en' ? 'en-GB' : 'tr'
document.documentElement.lang = language

/** Metinler modüllerde de okunduğu için sayfa yeniden yüklenir. */
export function setLanguage(value: string) {
  localStorage.setItem(saved, value)
  location.reload()
}

const texts: Record<Key, string> = language === 'en' ? en : tr

export function t(key: Key, values: Record<string, string | number> = {}): string {
  return texts[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name] ?? ''))
}

/** Dil dosyasında olmayabilecek anahtar için. */
export const textOr = (key: string, fallback: string): string => (key in texts ? texts[key as Key] : fallback)

export function errorText(code: string): string {
  return textOr(`error.${code}`, texts['error.unknown'])
}

const gigabytes = new Intl.NumberFormat(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })
export const formatSize = (bytes: number) => (bytes < 2 ** 20 && bytes > 0 ? `${Math.max(1, Math.round(bytes / 2 ** 10))} KB` : bytes >= 2 ** 20 && bytes < 2 ** 29 * 1.8 ? `${Math.round(bytes / 2 ** 20)} MB` : `${gigabytes.format(bytes / 2 ** 30)} GB`)
