import { describe, it, expect } from 'vitest'
import { getUrgencyLevel } from './types'

describe('getUrgencyLevel', () => {
  it('returns "past" for renewals before today (negative days)', () => {
    expect(getUrgencyLevel(-1)).toBe('past')
    expect(getUrgencyLevel(-120)).toBe('past')
  })

  it('returns "urgent" for today through 30 days out', () => {
    expect(getUrgencyLevel(0)).toBe('urgent')
    expect(getUrgencyLevel(15)).toBe('urgent')
    expect(getUrgencyLevel(30)).toBe('urgent')
  })

  it('returns "approaching" for 31 to 90 days out', () => {
    expect(getUrgencyLevel(31)).toBe('approaching')
    expect(getUrgencyLevel(90)).toBe('approaching')
  })

  it('returns "normal" beyond 90 days', () => {
    expect(getUrgencyLevel(91)).toBe('normal')
    expect(getUrgencyLevel(365)).toBe('normal')
  })
})
