/**
 * Generates a unique message ID for chat messages.
 * Format: msg-{timestamp}-{random}
 */
export function generateMessageId(): string {
  return `msg-${Date.now()}-${Math.random().toString(36).slice(2, 9)}`
}
