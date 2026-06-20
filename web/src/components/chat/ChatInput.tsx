import { useRef, useCallback, useEffect, forwardRef, useImperativeHandle } from 'react'
import { Button } from '@/components/ui/button'
import { Send, X, Loader2, CornerDownLeft, Mic, MicOff } from 'lucide-react'
import { cn } from '@/lib/utils'
import { useTextareaAutoSize } from '@/hooks/useTextareaAutoSize'
import { useSpeechToText } from '@/hooks/useSpeechToText'

const MIC_STOP_GUARD_MS = 1200

interface ChatInputProps {
  /** Current input value */
  value: string
  /** Called when input value changes */
  onChange: (value: string) => void
  /** Called when user submits (Enter key or button click) */
  onSubmit: () => void
  /** Called when user cancels (Esc key or cancel button) */
  onCancel?: () => void
  /** Whether a request is in progress */
  isLoading?: boolean
  /** Placeholder text */
  placeholder?: string
  /** Whether input is disabled */
  disabled?: boolean
  /** Show cancel button instead of send when loading */
  showCancelWhenLoading?: boolean
  /** Show keyboard hints below input */
  showKeyboardHints?: boolean
  /** Custom class for the container */
  className?: string
}

export interface ChatInputHandle {
  focus: () => void
}

/**
 * Shared chat input component with auto-sizing textarea and send/cancel buttons.
 * Used by both AIChat and InsightsChat for consistent styling and behavior.
 */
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
  // Ignore accidental second click/tap that can fire immediately after start
  const ignoreStopUntilRef = useRef(0)

  // Track finalized text (typed or final speech) to prevent interim results from compounding
  const committedTextRef = useRef(value)
  // Track whether speech recognition is active to distinguish speech vs typing changes
  const isListeningRef = useRef(false)

  // Expose focus method to parent
  useImperativeHandle(ref, () => ({
    focus: () => inputRef.current?.focus(),
  }))

  // Auto-resize textarea based on content
  useTextareaAutoSize(inputRef, value, 120)

  // Handle speech recognition transcript results
  const onTranscript = useCallback(
    (text: string, isInterim: boolean) => {
      const committed = committedTextRef.current
      const separator = committed.length > 0 && !committed.endsWith(' ') ? ' ' : ''
      const combined = committed + separator + text

      if (!isInterim) {
        committedTextRef.current = combined
      }

      onChange(combined)
    },
    [onChange]
  )

  const onSpeechError = useCallback((error: string) => {
    console.error('[STT] Speech recognition error:', error)
  }, [])

  const { isListening, isSupported, startListening, stopListening } = useSpeechToText({
    onTranscript,
    onError: onSpeechError,
  })

  // Keep isListeningRef in sync (direct assignment is more robust than useEffect)
  isListeningRef.current = isListening

  // Sync committedTextRef when parent changes value externally (e.g., submit clears, suggestion chips)
  useEffect(() => {
    if (!isListeningRef.current) {
      committedTextRef.current = value
    }
  }, [value])

  // Handle user typing (non-speech input)
  const handleChange = useCallback(
    (e: React.ChangeEvent<HTMLTextAreaElement>) => {
      const newValue = e.target.value
      if (!isListeningRef.current) {
        committedTextRef.current = newValue
      }
      onChange(newValue)
    },
    [onChange]
  )

  // Toggle mic on/off
  const handleMicToggle = useCallback(() => {
    if (isListening) {
      if (Date.now() < ignoreStopUntilRef.current) {
        return
      }
      stopListening()
    } else {
      committedTextRef.current = value
      ignoreStopUntilRef.current = Date.now() + MIC_STOP_GUARD_MS
      startListening()
    }
  }, [isListening, stopListening, startListening, value])

  // Handle keyboard shortcuts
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

  const isDisabled = disabled || isLoading
  const canSubmit = value.trim() && !isLoading

  return (
    <div className={cn(className)}>
      <div className="relative">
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
          'w-full resize-none rounded-xl border border-border/50 bg-muted/30 px-4 py-3 pr-32 text-sm',
          'placeholder:text-muted-foreground',
          'focus:outline-none focus:ring-2 focus:ring-violet-500/30 focus:border-violet-500/50',
          'transition-all',
          isDisabled && 'opacity-50 cursor-not-allowed'
        )}
        style={{ minHeight: '48px', maxHeight: '120px' }}
      />
      <div className="absolute right-2 top-1/2 -translate-y-1/2 flex items-center gap-1">
        {isSupported && !isLoading && (
          <Button
            type="button"
            size="icon"
            variant="ghost"
            className={cn(
              'h-8 w-8 rounded-lg',
              isListening && 'text-red-500 animate-pulse ring-2 ring-red-500/30'
            )}
            onClick={handleMicToggle}
            aria-label={isListening ? 'Stop recording' : 'Start recording'}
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
