import tr from './locales/tr.json'

export type Key = keyof typeof tr

export function t(key: Key, values: Record<string, string> = {}): string {
  return tr[key].replace(/\{(\w+)\}/g, (_, name: string) => values[name] ?? '')
}

export function errorText(code: string): string {
  const key = `error.${code}`
  return key in tr ? tr[key as Key] : tr['error.unknown']
}
