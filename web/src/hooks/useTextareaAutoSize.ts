import { useEffect, type RefObject } from 'react'

/**
 * Auto-resizes a textarea based on its content.
 * Resets height to auto first to get accurate scrollHeight, then caps at maxHeight.
 */
export function useTextareaAutoSize(
  textareaRef: RefObject<HTMLTextAreaElement | null>,
  value: string,
  maxHeight = 120
) {
  useEffect(() => {
    const textarea = textareaRef.current
    if (!textarea) return

    // Reset height to auto to get accurate scrollHeight
    textarea.style.height = 'auto'
    // Set height to scrollHeight, capped by maxHeight
    const newHeight = Math.min(textarea.scrollHeight, maxHeight)
    textarea.style.height = `${newHeight}px`
  }, [textareaRef, value, maxHeight])
}
