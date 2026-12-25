import tr from './locales/tr.json'

export type Key = keyof typeof tr

export function t(key: Key, values: Record<string, string | number> = {}): string {
  return tr[key].replace(/\{(\w+)\}/g, (_, name: string) => String(values[name] ?? ''))
}

/** Dil dosyasında olmayabilecek anahtar için. */
export const textOr = (key: string, fallback: string): string => (key in tr ? tr[key as Key] : fallback)

export function errorText(code: string): string {
  const key = `error.${code}`
  return key in tr ? tr[key as Key] : tr['error.unknown']
}

const gigabytes = new Intl.NumberFormat('tr', { minimumFractionDigits: 1, maximumFractionDigits: 1 })
export const formatSize = (bytes: number) => (bytes < 2 ** 20 && bytes > 0 ? `${Math.max(1, Math.round(bytes / 2 ** 10))} KB` : bytes >= 2 ** 20 && bytes < 2 ** 29 * 1.8 ? `${Math.round(bytes / 2 ** 20)} MB` : `${gigabytes.format(bytes / 2 ** 30)} GB`)
