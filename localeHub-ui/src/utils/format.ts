import type { JsonLeafValue } from '@/types/api'

export type LeafValueKind = 'string' | 'number' | 'boolean' | 'array' | 'null'

export function detectLeafKind(val: JsonLeafValue): LeafValueKind {
  if (val === null) return 'null'
  if (Array.isArray(val)) return 'array'
  if (typeof val === 'number') return 'number'
  if (typeof val === 'boolean') return 'boolean'
  return 'string'
}

export function formatLeafForInput(val: JsonLeafValue): string {
  if (val === null) return 'null'
  if (typeof val === 'string') return val
  return JSON.stringify(val)
}

export function formatLeafDisplay(val: JsonLeafValue | undefined): string {
  if (val === undefined) return ''
  if (val === null) return 'null'
  if (typeof val === 'string') return val
  return JSON.stringify(val)
}

export function parseLeafInput(raw: string, kind: LeafValueKind): { ok: true; value: JsonLeafValue } | { ok: false; error: string } {
  switch (kind) {
    case 'string':
      return { ok: true, value: raw }
    case 'null':
      return { ok: true, value: null }
    case 'boolean': {
      const lower = raw.trim().toLowerCase()
      if (lower === 'true') return { ok: true, value: true }
      if (lower === 'false') return { ok: true, value: false }
      return { ok: false, error: 'Enter true or false' }
    }
    case 'number': {
      const trimmed = raw.trim()
      if (trimmed === '' || Number.isNaN(Number(trimmed))) {
        return { ok: false, error: 'Enter a valid number' }
      }
      return { ok: true, value: Number(trimmed) }
    }
    case 'array': {
      try {
        const parsed = JSON.parse(raw)
        if (!Array.isArray(parsed)) {
          return { ok: false, error: 'Value must be a JSON array, e.g. ["a", "b"]' }
        }
        return { ok: true, value: parsed }
      } catch {
        return { ok: false, error: 'Invalid JSON array syntax' }
      }
    }
  }
}

export function slugify(input: string): string {
  return input
    .toLowerCase()
    .trim()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 64)
}

export function formatDateTime(iso?: string | null): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (Number.isNaN(d.getTime())) return iso
  return d.toLocaleString(undefined, {
    year: 'numeric',
    month: 'short',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}

export function downloadTextFile(filename: string, content: string, mime = 'application/json') {
  const blob = new Blob([content], { type: mime })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

export async function copyToClipboard(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}
