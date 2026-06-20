import { useState } from 'react'
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, fireEvent } from '@testing-library/react'
import { ChatInput } from './ChatInput'

const sttSpies = vi.hoisted(() => ({
  startListening: vi.fn(),
  stopListening: vi.fn(),
}))

vi.mock('@/hooks/useSpeechToText', async () => {
  const React = await import('react')

  return {
    useSpeechToText: () => {
      const [isListening, setIsListening] = React.useState(false)

      return {
        isListening,
        isSupported: true,
        startListening: () => {
          sttSpies.startListening()
          setIsListening(true)
        },
        stopListening: () => {
          sttSpies.stopListening()
          setIsListening(false)
        },
      }
    },
  }
})

function renderChatInput() {
  function Wrapper() {
    const [value, setValue] = useState('')
    return (
      <ChatInput
        value={value}
        onChange={setValue}
        onSubmit={vi.fn()}
      />
    )
  }

  return render(<Wrapper />)
}

describe('ChatInput microphone toggle', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.clearAllMocks()
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('ignores immediate stop toggle right after starting recording', () => {
    renderChatInput()

    fireEvent.click(screen.getByRole('button', { name: 'Start recording' }))
    expect(sttSpies.startListening).toHaveBeenCalledTimes(1)

    fireEvent.click(screen.getByRole('button', { name: 'Stop recording' }))
    expect(sttSpies.stopListening).not.toHaveBeenCalled()

    vi.advanceTimersByTime(1201)
    fireEvent.click(screen.getByRole('button', { name: 'Stop recording' }))
    expect(sttSpies.stopListening).toHaveBeenCalledTimes(1)
  })
})
