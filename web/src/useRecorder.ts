import { useEffect, useRef, useState } from 'react'
import { ApiError } from './api'
import { record, type Recording } from './audio'

/** Mikrofon kaydı; ekran kapanınca mikrofon da kapanır. */
export function useRecorder() {
  const [seconds, setSeconds] = useState<number | null>(null)
  const current = useRef<Recording | null>(null)
  const gone = useRef(false)
  useEffect(() => {
    gone.current = false
    return () => {
      gone.current = true
      current.current?.cancel()
    }
  }, [])
  const recording = seconds !== null
  useEffect(() => {
    if (!recording) return
    const timer = setInterval(() => setSeconds((n) => (n === null ? null : n + 1)), 1000)
    return () => clearInterval(timer)
  }, [recording])
  const end = () => {
    const r = current.current
    current.current = null
    setSeconds(null)
    return r
  }
  return {
    seconds,
    start: async () => {
      try {
        const r = await record()
        if (gone.current) return r.cancel()
        current.current = r
        setSeconds(0)
      } catch {
        throw new ApiError('no_microphone')
      }
    },
    stop: async () => {
      try {
        return await end()!.stop()
      } catch {
        throw new ApiError('bad_audio')
      }
    },
    cancel: () => end()?.cancel(),
  }
}

export const clock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
