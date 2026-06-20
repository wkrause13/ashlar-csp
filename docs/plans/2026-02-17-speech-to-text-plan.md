# Speech-to-Text for Chat Interfaces Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Add a microphone toggle button to all chat interfaces that uses the Web Speech API for browser-native speech-to-text transcription.

**Architecture:** A `useSpeechToText` custom hook wraps the Web Speech API (`webkitSpeechRecognition`/`SpeechRecognition`). The hook is consumed by `ChatInput.tsx`, which adds a mic toggle button left of the send button. Since all three chat interfaces (AIChat, InsightsChat, DocsAIChat) use `ChatInput`, they all get speech-to-text for free with no prop changes.

**Tech Stack:** Web Speech API (browser-native), React hooks, Lucide icons (`Mic`, `MicOff`), Tailwind CSS

---

### Task 1: Create `useSpeechToText` hook with tests

**Files:**
- Create: `web/src/hooks/useSpeechToText.ts`
- Create: `web/src/hooks/useSpeechToText.test.ts`

**Step 1: Write the test file**

Create `web/src/hooks/useSpeechToText.test.ts`:

```ts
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
  const MockSpeechRecognition = vi.fn(() => mockInstance)
  vi.stubGlobal('webkitSpeechRecognition', MockSpeechRecognition)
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
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })
    act(() => {
      result.current.stopListening()
    })

    expect(mockInstance.stop).toHaveBeenCalled()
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

  it('sets isListening to false on end event', () => {
    const { result } = renderHook(() =>
      useSpeechToText({ onTranscript: vi.fn() })
    )

    act(() => {
      result.current.startListening()
    })
    expect(result.current.isListening).toBe(true)

    act(() => {
      mockInstance.onend?.()
    })
    expect(result.current.isListening).toBe(false)
  })

  it('calls onError when speech recognition errors', () => {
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
```

**Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/hooks/useSpeechToText.test.ts`
Expected: FAIL — module `./useSpeechToText` not found

**Step 3: Write the hook implementation**

Create `web/src/hooks/useSpeechToText.ts`:

```ts
import { useState, useRef, useCallback, useEffect } from 'react'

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

function getSpeechRecognition(): typeof SpeechRecognition | undefined {
  if (typeof window === 'undefined') return undefined
  return (
    (window as unknown as { webkitSpeechRecognition?: typeof SpeechRecognition })
      .webkitSpeechRecognition ??
    (window as unknown as { SpeechRecognition?: typeof SpeechRecognition })
      .SpeechRecognition
  )
}

export function useSpeechToText({
  onTranscript,
  onError,
}: UseSpeechToTextOptions): UseSpeechToTextReturn {
  const [isListening, setIsListening] = useState(false)
  const recognitionRef = useRef<SpeechRecognition | null>(null)
  const isSupported = typeof getSpeechRecognition() !== 'undefined'

  const startListening = useCallback(() => {
    const SpeechRecognitionCtor = getSpeechRecognition()
    if (!SpeechRecognitionCtor) return

    const recognition = new SpeechRecognitionCtor()
    recognition.continuous = true
    recognition.interimResults = true
    recognition.lang = navigator.language || 'en-US'

    recognition.onresult = (event) => {
      for (let i = event.resultIndex; i < event.results.length; i++) {
        const result = event.results[i]
        onTranscript(result[0].transcript, !result.isFinal)
      }
    }

    recognition.onerror = (event) => {
      onError?.(event.error)
    }

    recognition.onend = () => {
      setIsListening(false)
      recognitionRef.current = null
    }

    recognitionRef.current = recognition
    recognition.start()
    setIsListening(true)
  }, [onTranscript, onError])

  const stopListening = useCallback(() => {
    recognitionRef.current?.stop()
  }, [])

  // Cleanup on unmount
  useEffect(() => {
    return () => {
      recognitionRef.current?.abort()
    }
  }, [])

  return { isListening, isSupported, startListening, stopListening }
}
```

**Step 4: Run tests to verify they pass**

Run: `cd web && npx vitest run src/hooks/useSpeechToText.test.ts`
Expected: All 9 tests PASS

**Step 5: Commit**

```bash
git add web/src/hooks/useSpeechToText.ts web/src/hooks/useSpeechToText.test.ts
git commit -m "feat: add useSpeechToText hook for Web Speech API integration"
```

---

### Task 2: Add mic button to ChatInput

**Files:**
- Modify: `web/src/components/chat/ChatInput.tsx`

**Step 1: Modify ChatInput to integrate speech-to-text**

Edit `web/src/components/chat/ChatInput.tsx` to:

1. Import `useSpeechToText` hook and `Mic`, `MicOff` from `lucide-react`
2. Add a `useRef` to track committed (non-interim) text so interim results can be shown without corrupting the value
3. Wire up `onTranscript`:
   - For interim results: display `committedText + " " + interimText` via `onChange`
   - For final results: update `committedText` to include the new final text, call `onChange`
4. Add the mic toggle button in the `absolute right-2 bottom-2` container, left of the existing send/cancel/hint button
5. Button shows `Mic` icon when idle, `MicOff` with pulsing red ring when listening
6. Hidden when `!isSupported` or when `isLoading`

The updated component (key changes only — integrate into existing structure):

```tsx
import { useRef, useCallback, forwardRef, useImperativeHandle } from 'react'
import { Button } from '@/components/ui/button'
import { Send, X, Loader2, CornerDownLeft, Mic, MicOff } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTextareaAutoSize } from '@/hooks/useTextareaAutoSize'
import { useSpeechToText } from '@/hooks/useSpeechToText'

// ... existing ChatInputProps and ChatInputHandle interfaces unchanged ...

export const ChatInput = forwardRef<ChatInputHandle, ChatInputProps>(function ChatInput({
  value,
  onChange,
  onSubmit,
  onCancel,
  isLoading = false,
  placeholder = 'Type a message...',
  disabled = false,
  showCancelWhenLoading = false,
  showKeyboardHints = false,
  className,
}, ref) {
  const inputRef = useRef<HTMLTextAreaElement>(null)
  // Track the "committed" text (typed + finalized speech) so interim results
  // can be appended without overwriting what the user already has.
  const committedTextRef = useRef(value)

  // Keep committedTextRef in sync when user types (non-speech changes)
  // We update this in onChange below, but also need to sync when value
  // changes from parent (e.g., after submit clears it).
  if (!isListeningRef.current) {
    committedTextRef.current = value
  }

  // Need a ref to track listening state for the sync check above
  const isListeningRef = useRef(false)

  useImperativeHandle(ref, () => ({
    focus: () => inputRef.current?.focus(),
  }))

  useTextareaAutoSize(inputRef, value, 120)

  const { isListening, isSupported, startListening, stopListening } = useSpeechToText({
    onTranscript: useCallback((text: string, isInterim: boolean) => {
      if (isInterim) {
        // Show interim text after committed text
        const prefix = committedTextRef.current
        const separator = prefix && !prefix.endsWith(' ') ? ' ' : ''
        onChange(prefix + separator + text)
      } else {
        // Final result: append to committed text
        const prefix = committedTextRef.current
        const separator = prefix && !prefix.endsWith(' ') ? ' ' : ''
        const newCommitted = prefix + separator + text
        committedTextRef.current = newCommitted
        onChange(newCommitted)
      }
    }, [onChange]),
  })

  // Keep the listening ref in sync
  isListeningRef.current = isListening

  // When parent clears value (e.g., after submit), reset committed text
  if (value === '' && committedTextRef.current !== '') {
    committedTextRef.current = ''
  }

  const handleKeyDown = useCallback(
    (e: React.KeyboardEvent) => {
      if (e.key === 'Enter' && !e.shiftKey) {
        e.preventDefault()
        if (!isLoading && value.trim()) {
          onSubmit()
        }
      }
      if (e.key === 'Escape' && isLoading && onCancel) {
        onCancel()
      }
    },
    [isLoading, value, onSubmit, onCancel]
  )

  const handleChange = useCallback(
    (e: React.ChangeEvent<HTMLTextAreaElement>) => {
      const newValue = e.target.value
      committedTextRef.current = newValue
      onChange(newValue)
    },
    [onChange]
  )

  const handleMicToggle = useCallback(() => {
    if (isListening) {
      stopListening()
    } else {
      // Sync committed text to current value before starting
      committedTextRef.current = value
      startListening()
    }
  }, [isListening, startListening, stopListening, value])

  const isDisabled = disabled || isLoading
  const canSubmit = value.trim() && !isLoading

  return (
    <div className={cn('relative', className)}>
      <textarea
        ref={inputRef}
        value={value}
        onChange={handleChange}
        onKeyDown={handleKeyDown}
        placeholder={placeholder}
        rows={1}
        disabled={isDisabled}
        aria-label="Message input"
        className={cn(
          'w-full resize-none rounded-xl border border-border/50 bg-muted/30 px-4 py-3 pr-20 text-sm',
          'placeholder:text-muted-foreground',
          'focus:outline-none focus:ring-2 focus:ring-violet-500/30 focus:border-violet-500/50',
          'transition-all',
          isDisabled && 'opacity-50 cursor-not-allowed'
        )}
        style={{ minHeight: '48px', maxHeight: '120px' }}
      />
      <div className="absolute right-2 bottom-2 flex items-center gap-1">
        {isSupported && !isLoading && (
          <Button
            size="icon"
            variant="ghost"
            className={cn(
              'h-8 w-8 rounded-lg',
              isListening && 'text-red-500 animate-pulse ring-2 ring-red-500/30'
            )}
            onClick={handleMicToggle}
            aria-label={isListening ? 'Stop recording' : 'Start recording'}
            type="button"
          >
            {isListening ? (
              <MicOff className="h-4 w-4" />
            ) : (
              <Mic className="h-4 w-4" />
            )}
          </Button>
        )}
        {showCancelWhenLoading && isLoading ? (
          <Button
            size="icon"
            variant="ghost"
            className="h-8 w-8"
            onClick={onCancel}
            aria-label="Cancel"
          >
            <X className="h-4 w-4" />
          </Button>
        ) : canSubmit ? (
          <Button
            size="icon"
            className="h-8 w-8 rounded-lg bg-violet-500 hover:bg-violet-600 text-white"
            onClick={onSubmit}
            disabled={isLoading}
            aria-label="Send message"
          >
            {isLoading ? (
              <Loader2 className="h-4 w-4 animate-spin" />
            ) : (
              <Send className="h-4 w-4" />
            )}
          </Button>
        ) : (
          <div className="flex items-center gap-1 text-xs text-muted-foreground pr-1">
            <CornerDownLeft className="h-3 w-3" />
            <span>Enter</span>
          </div>
        )}
      </div>
      {showKeyboardHints && (
        <p className="mt-2 text-xs text-muted-foreground">
          Press{' '}
          <kbd className="rounded border border-border/50 bg-secondary/50 px-1.5 py-0.5 text-[10px] font-medium">
            Enter
          </kbd>{' '}
          to send
          {isLoading && onCancel && (
            <>
              ,{' '}
              <kbd className="rounded border border-border/50 bg-secondary/50 px-1.5 py-0.5 text-[10px] font-medium">
                Esc
              </kbd>{' '}
              to cancel
            </>
          )}
        </p>
      )}
    </div>
  )
})

export { type ChatInputProps }
```

**Key changes from original:**
- Added `Mic`, `MicOff` imports from lucide-react
- Added `useSpeechToText` import
- Added `committedTextRef` and `isListeningRef` refs
- Changed `onChange` handler from inline to `handleChange` to track committed text
- Added `handleMicToggle` callback
- Changed textarea `pr-12` to `pr-20` to make room for the mic button
- Added mic button in the button area, before the send/cancel/hint section
- Mic button hidden when `!isSupported` or `isLoading`

**Step 2: Verify the frontend compiles**

Run: `cd web && npx tsc --noEmit`
Expected: No type errors

**Step 3: Manually verify in browser**

Run: `cd web && npm run dev`
Open http://localhost:5174, navigate to a chat interface, and verify:
- Mic button appears left of send area
- Click mic → starts listening (button turns red with pulse)
- Speak → text appears in textarea
- Click mic again → stops listening
- Edit text, hit Enter → sends as normal

**Step 4: Commit**

```bash
git add web/src/components/chat/ChatInput.tsx
git commit -m "feat: add speech-to-text mic button to ChatInput component"
```

---

### Notes

- **No new npm dependencies** — `Mic` and `MicOff` are already available in `lucide-react`, and the Web Speech API is browser-native.
- **No backend changes** — everything is client-side.
- **Browser support** — Works in Chrome, Edge, Safari. Firefox users won't see the mic button (`isSupported` will be false). This is by design.
- **The `committedTextRef` pattern** is important: it prevents interim speech results from being treated as "committed" text. Without it, each interim result would compound (e.g., "hel" → "hel hello" → "hel hello hello world").
