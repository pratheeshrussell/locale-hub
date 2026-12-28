import { describe, it, expect } from 'vitest'
import { deepMergeTranslations, StandardLocaleConsumer, t, type StorageLike } from './localeClient'

function createMemoryStorage(): StorageLike {
  const map = new Map<string, string>()
  return {
    getItem: (k) => map.get(k) ?? null,
    setItem: (k, v) => {
      map.set(k, v)
    },
    removeItem: (k) => {
      map.delete(k)
    },
  }
}

describe('deepMergeTranslations (Section 6 rules)', () => {
  it('merges nested objects recursively, retains missing bundled keys, replaces arrays wholesale, and preserves explicit null', () => {
    const bundled = {
      common: {
        save: 'Save',
        cancel: 'Cancel',
        steps: ['A', 'B', 'C'],
        banner: 'Default Banner',
      },
      auth: { login: 'Login' },
    }
    const remote = {
      common: {
        save: 'Save changes',
        steps: ['Only Step'],
        banner: null,
      },
    }

    const merged = deepMergeTranslations(bundled, remote)
    expect(t(merged, 'common.save')).toBe('Save changes')
    expect(t(merged, 'common.cancel')).toBe('Cancel')
    expect(t(merged, 'auth.login')).toBe('Login')
    expect(t(merged, 'common.steps')).toEqual(['Only Step'])
    expect(t(merged, 'common.banner')).toBeNull()
  })
})

describe('StandardLocaleConsumer', () => {
  const bundled = {
    en: { common: { save: 'Save', cancel: 'Cancel' } },
  }

  it('downloads remote translations, caches with ETag, handles 304, and survives invalid JSON or offline failures', async () => {
    const storage = createMemoryStorage()
    let callCount = 0

    const mockFetch: typeof fetch = async (_url, init) => {
      callCount++
      const headers = new Headers(init?.headers)
      if (callCount === 1) {
        return new Response(JSON.stringify({ common: { save: 'Save Now' } }), {
          status: 200,
          headers: { ETag: '"sha256:abc"', 'X-LocaleHub-Version': '3' },
        })
      }
      if (callCount === 2) {
        expect(headers.get('If-None-Match')).toBe('"sha256:abc"')
        return new Response(null, {
          status: 304,
          headers: { ETag: '"sha256:abc"', 'X-LocaleHub-Version': '3' },
        })
      }
      // Call 3: invalid JSON must NOT clobber cache
      return new Response('{broken json', { status: 200 })
    }

    const client = new StandardLocaleConsumer({
      baseUrl: 'http://localhost:8088',
      projectSlug: 'banking',
      bundled,
      storage,
      fetchImpl: mockFetch,
    })

    // 1. Initial 200 OK
    const r1 = await client.syncLocale('en')
    expect(r1.status.httpStatus).toBe(200)
    expect(t(r1.effective, 'common.save')).toBe('Save Now')
    expect(t(r1.effective, 'common.cancel')).toBe('Cancel')

    // 2. Conditional 304 Not Modified
    const r2 = await client.syncLocale('en')
    expect(r2.status.httpStatus).toBe(304)
    expect(t(r2.effective, 'common.save')).toBe('Save Now')

    // 3. Invalid remote payload must keep cached value intact
    const r3 = await client.syncLocale('en')
    expect(r3.status.httpStatus).toBe('error')
    expect(t(r3.effective, 'common.save')).toBe('Save Now')

    // 4. Offline simulation keeps cached value intact
    const r4 = await client.syncLocale('en', true)
    expect(r4.status.httpStatus).toBe('offline')
    expect(t(r4.effective, 'common.save')).toBe('Save Now')
  })
})
