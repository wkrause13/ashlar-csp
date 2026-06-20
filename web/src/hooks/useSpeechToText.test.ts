import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { renderHook, act } from '@testing-library/react'
import { useSpeechToText } from './useSpeechToText'

// Mock SpeechRecognition
function createMockRecognition() {
  const instance = {
    continuous: false,
    interimResults: false,
    lang: '',
    onresult: null as ((event: unknown) => void) | null,
    onerror: null as ((event: unknown) => void) | null,
    onend: null as (() => void) | null,
    start: vi.fn(),
    stop: vi.fn(),
    abort: vi.fn(),
  }
  return instance
}

let mockInstance: ReturnType<typeof createMockRecognition>

beforeEach(() => {
  mockInstance = createMockRecognition()
  function MockSpeechRecognition() {
    return mockInstance
  }
  vi.stubGlobal(
    'webkitSpeechRecognition',
    MockSpeechRecognition as unknown as { new (): ReturnType<typeof createMockRecognition> }
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe('useSpeechToText', () => {
  it('reports isSupported=true when webkitSpeechRecognition exists', () => {
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )
    expect(result.current.isSupported).toBe(true)
  })

  it('reports isSupported=false when SpeechRecognition is missing', () => {
    vi.unstubAllGlobals()
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )
    expect(result.current.isSupported).toBe(false)
  })

  it('starts listening when startListening is called', () => {
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })

    expect(result.current.isListening).toBe(true)
    expect(mockInstance.start).toHaveBeenCalled()
    expect(mockInstance.continuous).toBe(true)
    expect(mockInstance.interimResults).toBe(true)
  })

  it('stops listening when stopListening is called', () => {
    const nowSpy = vi.spyOn(Date, 'now')
    nowSpy.mockReturnValue(1000)

    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })
    nowSpy.mockReturnValue(2500)
    act(() => {
      result.current.stopListening()
    })

    expect(mockInstance.stop).toHaveBeenCalled()
    nowSpy.mockRestore()
  })

  it('ignores stopListening when called immediately after start', () => {
    const nowSpy = vi.spyOn(Date, 'now')
    nowSpy.mockReturnValue(1000)

    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })

    nowSpy.mockReturnValue(1100)
    act(() => {
      result.current.stopListening()
    })

    expect(mockInstance.stop).not.toHaveBeenCalled()
    expect(result.current.isListening).toBe(true)
    nowSpy.mockRestore()
  })

  it('calls onTranscript with final results', () => {
    const onTranscript = vi.fn()
    const { result } = renderHook(() => useSpeechToText({ onTranscript }))

    act(() => {
      result.current.startListening()
    })

    // Simulate a final speech result
    act(() => {
      mockInstance.onresult?.({
        resultIndex: 0,
        results: [
          { isFinal: true, 0: { transcript: 'hello world' }, length: 1 },
        ],
      })
    })

    expect(onTranscript).toHaveBeenCalledWith('hello world', false)
  })

  it('calls onTranscript with interim results', () => {
    const onTranscript = vi.fn()
    const { result } = renderHook(() => useSpeechToText({ onTranscript }))

    act(() => {
      result.current.startListening()
    })

    act(() => {
      mockInstance.onresult?.({
        resultIndex: 0,
        results: [
          { isFinal: false, 0: { transcript: 'hel' }, length: 1 },
        ],
      })
    })

    expect(onTranscript).toHaveBeenCalledWith('hel', true)
  })

  it('calls onTranscript when result data is exposed via item() and resultIndex is missing', () => {
    const onTranscript = vi.fn()
    const { result } = renderHook(() => useSpeechToText({ onTranscript }))

    act(() => {
      result.current.startListening()
    })

    const alternative = { transcript: 'hello world', confidence: 1 }
    const speechResult = {
      isFinal: true,
      length: 1,
      item: (index: number) => (index === 0 ? alternative : undefined),
    }
    const resultList = {
      length: 1,
      item: (index: number) => (index === 0 ? speechResult : undefined),
    }

    act(() => {
      mockInstance.onresult?.({
        results: resultList,
      })
    })

    expect(onTranscript).toHaveBeenCalledWith('hello world', false)
  })

  it('falls back to the first available result when resultIndex is out of range', () => {
    const onTranscript = vi.fn()
    const { result } = renderHook(() => useSpeechToText({ onTranscript }))

    act(() => {
      result.current.startListening()
    })

    act(() => {
      mockInstance.onresult?.({
        resultIndex: 1,
        results: [
          { isFinal: true, 0: { transcript: 'fallback transcript' }, length: 1 },
        ],
      })
    })

    expect(onTranscript).toHaveBeenCalledWith('fallback transcript', false)
  })

  it('sets isListening to false on end event when user stopped', () => {
    const nowSpy = vi.spyOn(Date, 'now')
    nowSpy.mockReturnValue(1000)

    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })
    expect(result.current.isListening).toBe(true)

    // User explicitly stops, then onend fires
    nowSpy.mockReturnValue(2500)
    act(() => {
      result.current.stopListening()
    })
    act(() => {
      mockInstance.onend?.()
    })
    expect(result.current.isListening).toBe(false)
    nowSpy.mockRestore()
  })

  it('calls onError for non-restartable errors', () => {
    const onError = vi.fn()
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn(), onError })
    )

    act(() => {
      result.current.startListening()
    })

    act(() => {
      mockInstance.onerror?.({ error: 'not-allowed' })
    })

    expect(onError).toHaveBeenCalledWith('not-allowed')
  })

  it('does not call onError for no-speech (restartable error)', () => {
    const onError = vi.fn()
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn(), onError })
    )

    act(() => {
      result.current.startListening()
    })

    act(() => {
      mockInstance.onerror?.({ error: 'no-speech' })
    })

    expect(onError).not.toHaveBeenCalled()
  })

  it('auto-restarts recognition after no-speech error', () => {
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })
    expect(result.current.isListening).toBe(true)
    expect(mockInstance.start).toHaveBeenCalledTimes(1)

    // Simulate no-speech error followed by onend
    act(() => {
      mockInstance.onerror?.({ error: 'no-speech' })
      mockInstance.onend?.()
    })

    // Should still be listening (auto-restarted)
    expect(result.current.isListening).toBe(true)
    // A new recognition instance was started
    expect(mockInstance.start).toHaveBeenCalledTimes(2)
  })

  it('auto-restarts recognition after silent end with no error', () => {
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })
    expect(result.current.isListening).toBe(true)
    expect(mockInstance.start).toHaveBeenCalledTimes(1)

    act(() => {
      mockInstance.onend?.()
    })

    expect(result.current.isListening).toBe(true)
    expect(mockInstance.start).toHaveBeenCalledTimes(2)
  })

  it('does not auto-restart after non-restartable error', () => {
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })

    act(() => {
      mockInstance.onerror?.({ error: 'not-allowed' })
      mockInstance.onend?.()
    })

    expect(result.current.isListening).toBe(false)
    expect(mockInstance.start).toHaveBeenCalledTimes(1)
  })

  it('does not auto-restart after user explicitly stops', () => {
    const nowSpy = vi.spyOn(Date, 'now')
    nowSpy.mockReturnValue(1000)

    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })

    // User stops, then no-speech error + end fires
    nowSpy.mockReturnValue(2500)
    act(() => {
      result.current.stopListening()
    })
    act(() => {
      mockInstance.onerror?.({ error: 'no-speech' })
      mockInstance.onend?.()
    })

    expect(result.current.isListening).toBe(false)
    expect(mockInstance.start).toHaveBeenCalledTimes(1)
    nowSpy.mockRestore()
  })

  it('does nothing when startListening called on unsupported browser', () => {
    vi.unstubAllGlobals()
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })

    expect(result.current.isListening).toBe(false)
  })

  it('reports start failure and keeps isListening false when recognition.start throws', () => {
    mockInstance.start.mockImplementation(() => {
      throw new Error('start failed')
    })
    const onError = vi.fn()
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn(), onError })
    )

    expect(() => {
      act(() => {
        result.current.startListening()
      })
    }).not.toThrow()

    expect(onError).toHaveBeenCalledWith('start-failed')
    expect(result.current.isListening).toBe(false)
  })

  it('aborts recognition on unmount while listening', () => {
    const { result, unmount } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })

    unmount()
    expect(mockInstance.abort).toHaveBeenCalled()
  })
})
