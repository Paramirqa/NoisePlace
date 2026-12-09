import assert from 'node:assert/strict'
import { afterEach, describe, it } from 'node:test'
import { ApiError, request } from '../src/services/http.ts'
const originalFetch = globalThis.fetch
const originalStorageDescriptor = Object.getOwnPropertyDescriptor(globalThis, 'sessionStorage')
afterEach(() => {
  globalThis.fetch = originalFetch
  if (originalStorageDescriptor) Object.defineProperty(globalThis, 'sessionStorage', originalStorageDescriptor)
  else delete globalThis.sessionStorage
})
describe('request', () => {
  it('sends JSON requests and decodes the response', async () => {
    let captured
    globalThis.fetch = async (url, options) => {
      captured = { url, options }
      return new Response(JSON.stringify({ id: 7 }), { status: 200 })
    }
    assert.deepEqual(await request('/artists', { method: 'POST', body: '{"name":"Artist"}' }), { id: 7 })
    assert.equal(captured.url, 'http://localhost:8080/api/v1/artists')
    assert.equal(captured.options.headers.get('Content-Type'), 'application/json')
  })
  it('adds a Bearer token only for authenticated requests', async () => {
    Object.defineProperty(globalThis, 'sessionStorage', { configurable: true, value: { getItem: () => 'test-token' } })
    let headers
    globalThis.fetch = async (_url, options) => { headers = options.headers; return new Response('{"ok":true}') }
    await request('/users/me', {}, true)
    assert.equal(headers.get('Authorization'), 'Bearer test-token')
    await request('/artists')
    assert.equal(headers.has('Authorization'), false)
  })
  it('normalizes network errors', async () => {
    globalThis.fetch = async () => { throw new Error('socket error') }
    await assert.rejects(request('/artists'), error => error instanceof ApiError && error.status === 0)
  })
  it('returns a normalized HTTP error with the backend message', async () => {
    globalThis.fetch = async () => new Response('{"error":"Artist not found"}', { status: 404 })
    await assert.rejects(request('/artists/999'), error =>
      error instanceof ApiError && error.status === 404 && error.message === 'Artist not found')
  })
  it('handles empty 204 responses', async () => {
    globalThis.fetch = async () => new Response(null, { status: 204 })
    assert.equal(await request('/users/me', { method: 'DELETE' }), undefined)
  })
})
