import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { describeNotifications } from '../src/services/notifications.ts'

test('alerts name a single record, count several, and link to the matching list', () => {
  const now = new Date(2026, 11, 30, 12)
  const [one, many, expiring] = describeNotifications([
    { type: 'quotes-to-approve', severity: 'action', count: 1, reference: 'QT-2026-0013' },
    { type: 'orders-late', severity: 'danger', count: 3 },
    { type: 'quotes-expiring', severity: 'warning', count: 2 },
    { type: 'something-newer', severity: 'action', count: 1 },
  ], now)
  assert.equal(one.text, 'QT-2026-0013: quote is waiting for your approval')
  assert.equal(one.to, '/quotes?status=pending-approval')
  assert.equal(many.text, '3 purchase orders are past their delivery date')
  assert.equal(expiring.to, '/quotes?status=sent&validFrom=2026-12-30&validTo=2027-01-06')
})

test('every alert the API can send has a text and a link', async () => {
  const source = await readFile(new URL('../../crm-api/internal/handlers/notifications.go', import.meta.url), 'utf8')
  const types = [...source.matchAll(/add\(.*?, "([a-z-]+)", "(?:action|warning|danger)"/g)].map(m => m[1])
  assert.ok(types.length >= 11, `found ${types.length}`)
  assert.equal(describeNotifications(types.map(type => ({ type, severity: 'action', count: 1 }))).length, types.length)
})
