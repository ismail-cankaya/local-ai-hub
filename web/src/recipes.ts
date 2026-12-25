import type { Key } from './i18n'

export interface Field {
  /** Metin dosyasındaki ad ve örnek. */
  label: Key
  placeholder?: string
  secret?: boolean
}

/** Hazır bağlantı. Paket sürümleri sabittir; yenisi denenmeden değiştirilmez. */
export interface Recipe {
  id: 'folder' | 'github' | 'calendar'
  name: Key
  about: Key
  fields: Field[]
  build: (values: string[]) => { command?: string; args?: string[]; url?: string; secrets?: Record<string, string> }
}

export const recipes: Recipe[] = [
  {
    id: 'folder',
    name: 'recipe.folder',
    about: 'recipe.folder.about',
    fields: [{ label: 'recipe.folder.path', placeholder: 'D:\\Belgeler' }],
    build: ([path]) => ({ command: 'npx', args: ['-y', '@modelcontextprotocol/server-filesystem@2.5.0', path!] }),
  },
  {
    id: 'github',
    name: 'recipe.github',
    about: 'recipe.github.about',
    fields: [{ label: 'recipe.github.token', secret: true }],
    build: ([token]) => ({ url: 'https://api.githubcopilot.com/mcp/', secrets: { Authorization: `Bearer ${token}` } }),
  },
  {
    id: 'calendar',
    name: 'recipe.calendar',
    about: 'recipe.calendar.about',
    fields: [{ label: 'recipe.calendar.keys', placeholder: 'C:\\Users\\ben\\gcp-oauth.keys.json' }],
    build: ([keys]) => ({ command: 'npx', args: ['-y', '@cocal/google-calendar-mcp@2.8.1'], secrets: { GOOGLE_OAUTH_CREDENTIALS: keys! } }),
  },
]

/** Komut satırını parçalara ayırır; çift tırnak içindeki boşluk korunur. */
export function splitCommand(line: string): string[] {
  return [...line.matchAll(/"([^"]*)"|(\S+)/g)].map((m) => m[1] ?? m[2]!)
}

/** "AD=değer" satırlarını okur; biçimi bozuk satır varsa null. */
export function parseSecrets(text: string): Record<string, string> | null {
  const out: Record<string, string> = {}
  for (const line of text.split('\n').map((l) => l.trim()).filter(Boolean)) {
    const at = line.indexOf('=')
    if (at < 1) return null
    out[line.slice(0, at).trim()] = line.slice(at + 1).trim()
  }
  return out
}
