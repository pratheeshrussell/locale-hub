import { describe, it, expect } from 'vitest'
import {
  detectLeafKind,
  formatLeafDisplay,
  formatLeafForInput,
  parseLeafInput,
  slugify,
} from '@/utils/format'

describe('format utilities', () => {
  it('detects leaf JSON value kinds accurately', () => {
    expect(detectLeafKind('hello')).toBe('string')
    expect(detectLeafKind(42)).toBe('number')
    expect(detectLeafKind(true)).toBe('boolean')
    expect(detectLeafKind(null)).toBe('null')
    expect(detectLeafKind(['a', 'b'])).toBe('array')
  })

  it('parses leaf inputs across all supported JSON leaf types', () => {
    expect(parseLeafInput('Save & Exit', 'string')).toEqual({ ok: true, value: 'Save & Exit' })
    expect(parseLeafInput('anything', 'null')).toEqual({ ok: true, value: null })
    expect(parseLeafInput('true', 'boolean')).toEqual({ ok: true, value: true })
    expect(parseLeafInput('not-bool', 'boolean').ok).toBe(false)
    expect(parseLeafInput('3.14', 'number')).toEqual({ ok: true, value: 3.14 })
    expect(parseLeafInput('["one", "two"]', 'array')).toEqual({ ok: true, value: ['one', 'two'] })
    expect(parseLeafInput('{"bad": 1}', 'array').ok).toBe(false)
  })

  it('formats values cleanly for display and input', () => {
    expect(formatLeafForInput(null)).toBe('null')
    expect(formatLeafForInput(['x', 'y'])).toBe('["x","y"]')
    expect(formatLeafDisplay(undefined)).toBe('')
    expect(formatLeafDisplay(null)).toBe('null')
  })

  it('slugifies project names into valid URL slugs', () => {
    expect(slugify('Banking Portal 2.0!')).toBe('banking-portal-2-0')
    expect(slugify('  My App  ')).toBe('my-app')
  })
})
