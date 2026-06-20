import { describe, it, expect } from 'vitest'
import {
  isoToDayOffset,
  computeInitialView,
  computeContentExtent,
  dayToPosition,
  buildDayTicks,
  zoomView,
  panViewByDays,
} from './RenewalTimeline.logic'

// Fixed "today" for deterministic offsets: 2026-06-17
const today = new Date(2026, 5, 17)

describe('isoToDayOffset', () => {
  it('is 0 for today', () => {
    expect(isoToDayOffset('2026-06-17', today)).toBe(0)
  })
  it('is positive for future dates', () => {
    expect(isoToDayOffset('2026-06-27', today)).toBe(10)
  })
  it('is negative for past dates', () => {
    expect(isoToDayOffset('2026-06-07', today)).toBe(-10)
    expect(isoToDayOffset('2026-03-19', today)).toBe(-90)
  })
})

describe('computeInitialView', () => {
  it('defaults to today -> +120d with no range', () => {
    expect(computeInitialView({ today })).toEqual({ start: 0, end: 120 })
  })
  it('follows a past->future range exactly', () => {
    expect(
      computeInitialView({ dateFrom: '2026-03-19', dateTo: '2026-06-17', today }),
    ).toEqual({ start: -90, end: 0 })
  })
  it('looks back from a past start to today when no end is given', () => {
    expect(computeInitialView({ dateFrom: '2026-03-19', today })).toEqual({
      start: -90,
      end: 0,
    })
  })
  it('extends forward from a future start when no end is given', () => {
    expect(computeInitialView({ dateFrom: '2026-06-27', today })).toEqual({
      start: 10,
      end: 130,
    })
  })
  it('guards against an inverted/zero range', () => {
    const v = computeInitialView({ dateFrom: '2026-06-17', dateTo: '2026-06-17', today })
    expect(v.end).toBeGreaterThan(v.start)
  })
})

describe('computeContentExtent', () => {
  it('expands to cover data, view, and today', () => {
    const view = { start: -30, end: 60 }
    expect(computeContentExtent(view, [-200, 5, 300])).toEqual({
      start: -200,
      end: 300,
    })
  })
  it('always includes today (0)', () => {
    expect(computeContentExtent({ start: 10, end: 50 }, [20, 40])).toEqual({
      start: 0,
      end: 50,
    })
  })
})

describe('dayToPosition', () => {
  it('maps the window edges to 0 and 100', () => {
    const view = { start: -90, end: 30 }
    expect(dayToPosition(-90, view)).toBe(0)
    expect(dayToPosition(30, view)).toBe(100)
  })
  it('places today proportionally inside a past->future window', () => {
    expect(dayToPosition(0, { start: -90, end: 30 })).toBe(75)
  })
})

describe('buildDayTicks', () => {
  it('labels past ticks as "Nd ago" and zero as "Today"', () => {
    const ticks = buildDayTicks({ start: -90, end: 30 })
    const labels = ticks.map((t) => t.label)
    expect(labels).toContain('90d ago')
    expect(labels).toContain('30d ago')
    expect(labels).toContain('Today')
    expect(labels).toContain('30d')
    expect(labels).not.toContain('60d') // outside the window
  })
})

describe('zoomView', () => {
  it('zooms in around the center', () => {
    expect(zoomView({ start: 0, end: 100 }, 0.5)).toEqual({ start: 25, end: 75 })
  })
  it('respects the minimum span', () => {
    const v = zoomView({ start: 0, end: 100 }, 0.01, 14)
    expect(v.end - v.start).toBe(14)
  })
})

describe('panViewByDays', () => {
  const content = { start: -100, end: 100 }
  it('shifts the window by whole days', () => {
    expect(panViewByDays({ start: 0, end: 50 }, -20, content)).toEqual({
      start: -20,
      end: 30,
    })
  })
  it('clamps to the content extent', () => {
    expect(panViewByDays({ start: -90, end: -40 }, -50, content)).toEqual({
      start: -100,
      end: -50,
    })
  })
})
