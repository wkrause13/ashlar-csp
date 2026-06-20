import { useState, useRef, useEffect } from 'react'

// Web Speech API type declarations (not included in standard DOM lib)
interface SpeechRecognitionResult {
  readonly isFinal: boolean
  readonly length: number
  item(index: number): SpeechRecognitionAlternative
  [index: number]: SpeechRecognitionAlternative
}

interface SpeechRecognitionAlternative {
  readonly transcript: string
  readonly confidence: number
}

interface SpeechRecognitionResultList {
  readonly length: number
  item(index: number): SpeechRecognitionResult
  [index: number]: SpeechRecognitionResult
}

interface SpeechRecognitionEvent {
  readonly resultIndex: number
  readonly results: SpeechRecognitionResultList
}

interface SpeechRecognitionErrorEvent {
  readonly error: string
}

interface SpeechRecognitionInstance {
  continuous: boolean
  interimResults: boolean
  lang: string
  onresult: ((event: SpeechRecognitionEvent) => void) | null
  onerror: ((event: SpeechRecognitionErrorEvent) => void) | null
  onend: (() => void) | null
  start(): void
  stop(): void
  abort(): void
}

interface SpeechRecognitionConstructor {
  new (): SpeechRecognitionInstance
}

interface UseSpeechToTextOptions {
  /** Called when transcript text is available */
  onTranscript: (text: string, isInterim: boolean) => void
  /** Called on recognition error */
  onError?: (error: string) => void
}

interface UseSpeechToTextReturn {
  /** Whether speech recognition is currently active */
  isListening: boolean
  /** Whether the browser supports speech recognition */
  isSupported: boolean
  /** Start speech recognition */
  startListening: () => void
  /** Stop speech recognition */
  stopListening: () => void
}

// Errors that are transient and should trigger auto-restart
const RESTARTABLE_ERRORS = new Set(['no-speech', 'aborted'])
const START_FAILED_ERROR = 'start-failed'
const STOP_GUARD_MS = 1200

function logDebug(...args: unknown[]) {
  if (!import.meta.env.DEV) return
  console.log('[STT]', ...args)
}

function getSpeechRecognition(): SpeechRecognitionConstructor | undefined {
  if (typeof window === 'undefined') return undefined
  return (
    (window as unknown as { webkitSpeechRecognition?: SpeechRecognitionConstructor })
      .webkitSpeechRecognition ??
    (window as unknown as { SpeechRecognition?: SpeechRecognitionConstructor })
      .SpeechRecognition
  )
}

export function useSpeechToText({
  onTranscript,
  onError,
}: UseSpeechToTextOptions): UseSpeechToTextReturn {
  const [isListening, setIsListening] = useState(false)
  const recognitionRef = useRef<SpeechRecognitionInstance | null>(null)
  // Tracks whether the user wants recognition active (vs browser ending it on its own)
  const wantsToListenRef = useRef(false)
  const lastErrorRef = useRef<string | null>(null)
  const startedAtRef = useRef<number | null>(null)
  const isSupported = typeof getSpeechRecognition() !== 'undefined'

  function startRecognition(): boolean {
    logDebug('startRecognition called')
    const SpeechRecognitionCtor = getSpeechRecognition()
    if (!SpeechRecognitionCtor) return false

    const recognition = new SpeechRecognitionCtor()
    recognition.continuous = true
    recognition.interimResults = true
    recognition.lang = navigator.language || 'en-US'

    recognition.onresult = (event) => {
      logDebug('onresult', {
        resultsLength: event.results.length,
        wantsToListen: wantsToListenRef.current,
      })
      const hasUsableResultIndex =
        Number.isInteger(event.resultIndex) &&
        event.resultIndex >= 0 &&
        event.resultIndex < event.results.length
      const startIndex = hasUsableResultIndex ? event.resultIndex : 0

      for (let i = startIndex; i < event.results.length; i++) {
        const result = (event.results[i] ?? event.results.item(i)) as
          | SpeechRecognitionResult
          | undefined
        const alternative = (result?.[0] ?? result?.item(0)) as
          | SpeechRecognitionAlternative
          | undefined
        const transcript = alternative?.transcript?.trim()

        if (!result || !transcript) {
          continue
        }

        onTranscript(transcript, !result.isFinal)
      }
    }

    recognition.onerror = (event) => {
      logDebug('onerror', { error: event.error, wantsToListen: wantsToListenRef.current })
      lastErrorRef.current = event.error
      if (!RESTARTABLE_ERRORS.has(event.error)) {
        onError?.(event.error)
      }
    }

    recognition.onend = () => {
      logDebug('onend', {
        wantsToListen: wantsToListenRef.current,
        lastError: lastErrorRef.current,
      })
      recognitionRef.current = null

      const shouldAutoRestart =
        wantsToListenRef.current &&
        (lastErrorRef.current === null || RESTARTABLE_ERRORS.has(lastErrorRef.current))
      logDebug('shouldAutoRestart', { shouldAutoRestart })
      if (shouldAutoRestart) {
        lastErrorRef.current = null
        if (startRecognition()) {
          return
        }
      }

      logDebug('onend: setting wantsToListen = false (no auto-restart)')
      wantsToListenRef.current = false
      startedAtRef.current = null
      setIsListening(false)
    }

    lastErrorRef.current = null
    recognitionRef.current = recognition
    try {
      recognition.start()
      return true
    } catch {
      recognitionRef.current = null
      onError?.(START_FAILED_ERROR)
      return false
    }
  }

  function startListening() {
    logDebug('startListening', {
      wantsToListen: wantsToListenRef.current,
      isSupported,
    })
    if (wantsToListenRef.current || !isSupported) return

    logDebug('startListening: setting wantsToListen = true')
    wantsToListenRef.current = true
    startedAtRef.current = Date.now()
    if (startRecognition()) {
      setIsListening(true)
      return
    }

    logDebug('startListening: startRecognition failed, setting wantsToListen = false')
    wantsToListenRef.current = false
    startedAtRef.current = null
    setIsListening(false)
  }

  function stopListening() {
    const startedAt = startedAtRef.current
    if (startedAt != null) {
      const elapsed = Date.now() - startedAt
      if (elapsed < STOP_GUARD_MS) {
        logDebug('stopListening ignored due startup guard', { elapsed })
        return
      }
    }
    logDebug('stopListening: setting wantsToListen = false')
    wantsToListenRef.current = false
    startedAtRef.current = null
    recognitionRef.current?.stop()
  }

  // Cleanup on unmount
  useEffect(() => {
    return () => {
      logDebug('cleanup: setting wantsToListen = false and aborting')
      wantsToListenRef.current = false
      startedAtRef.current = null
      recognitionRef.current?.abort()
    }
  }, [])

  return { isListening, isSupported, startListening, stopListening }
}
