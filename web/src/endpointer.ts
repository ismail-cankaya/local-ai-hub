export const RATE = 16000
export const FRAME = 320 // 20 ms

const PRE_ROLL = 15 // 300 ms: ilk hece kaybolmasın
const FLOOR_WINDOW = 150 // 3 sn
const MIN_LEVEL = 0.008
const MAX_FRAMES = 60 * 50 // bir dakika

/** Ses akışından konuşmanın başını ve sonunu bulur. Eşik, ortamın son üç saniyedeki en sessiz ânına göre kurulur. */
export class Endpointer {
  /** Asistan konuşurken açılır: hoparlörden sızan ses söz sanılmasın diye daha yüksek ve uzun ses ister. */
  guarded = false
  private recent: Float32Array[] = []
  private speech: Float32Array[] | null = null
  private levels: number[] = []
  private smooth = 0
  private loud = 0
  private quiet = 0

  /** @param pause Cümleyi bitiren sessizlik, 20 ms'lik parça sayısı. */
  constructor(private onStart: () => void, private onEnd: (speech: Float32Array[]) => void, private pause = 65) {}

  push(frame: Float32Array) {
    let sum = 0
    for (const s of frame) sum += s * s
    const level = Math.sqrt(sum / frame.length)
    this.smooth = this.levels.length ? this.smooth + (level - this.smooth) * 0.5 : level
    this.levels.push(this.smooth)
    if (this.levels.length > FLOOR_WINDOW) this.levels.shift()
    const floor = Math.min(...this.levels)
    // İlk 200 ms ortam dinlenir.
    const loud = this.levels.length > 10 && this.smooth > Math.max(MIN_LEVEL, floor * 3) * (this.guarded && !this.speech ? 2.5 : 1)

    if (!this.speech) {
      this.recent.push(frame)
      this.loud = loud ? this.loud + 1 : 0
      const needed = this.guarded ? 18 : 10
      if (this.recent.length > PRE_ROLL + needed) this.recent.shift()
      if (this.loud < needed) return
      this.speech = this.recent
      this.recent = []
      this.quiet = 0
      this.onStart()
      return
    }
    this.speech.push(frame)
    this.quiet = loud ? 0 : this.quiet + 1
    if (this.quiet < this.pause && this.speech.length < MAX_FRAMES) return
    const done = this.speech
    this.speech = null
    this.loud = 0
    this.onEnd(done)
  }
}
