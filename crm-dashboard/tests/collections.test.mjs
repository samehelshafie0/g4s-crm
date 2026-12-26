import test from 'node:test'
import assert from 'node:assert/strict'
import { allPages } from '../src/services/collections.ts'

const wait = ms => new Promise(resolve => setTimeout(resolve, ms))
/** A list of `total` numbers whose later pages answer first. */
function api(total, { failOn, grow } = {}) {
  const seen = { pages: [], active: 0, peak: 0 }
  const list = async ({ page, limit, ...rest }) => {
    seen.pages.push(page); seen.rest = rest
    seen.peak = Math.max(seen.peak, ++seen.active)
    await wait(20 - page)
    seen.active--
    if (page === failOn) throw new Error('page failed')
    const count = grow && page > 1 ? grow : total
    const data = Array.from({ length: count }, (_, i) => i).slice((page - 1) * limit, page * limit)
    return { success: true, data, meta: { page, limit, total: count, totalPages: Math.max(1, Math.ceil(count / limit)) } }
  }
  return { list, seen }
}

test('every page arrives once and in order, a few at a time', async () => {
  const { list, seen } = api(935)
  assert.deepEqual(await allPages(list, { q: 'cam' }), Array.from({ length: 935 }, (_, i) => i))
  assert.deepEqual([...seen.pages].sort((a, b) => a - b), [1, 2, 3, 4, 5, 6, 7, 8, 9, 10])
  assert.equal(seen.peak, 4)
  assert.deepEqual(seen.rest, { q: 'cam' })
})

test('one page, an empty list and a list without page details need one request', async () => {
  for (const total of [0, 7, 100]) {
    const { list, seen } = api(total)
    assert.equal((await allPages(list)).length, total)
    assert.deepEqual(seen.pages, [1])
  }
  assert.deepEqual(await allPages(async () => ({ success: true, data: [1, 2] })), [1, 2])
  assert.deepEqual(await allPages(async () => ({ success: true, data: null })), [])
})

test('a page added while loading is fetched too', async () => {
  const { list } = api(200, { grow: 250 })
  assert.equal((await allPages(list)).length, 250)
})

test('a failed page fails the whole load and stops asking for more', async () => {
  const { list, seen } = api(3000, { failOn: 3 })
  await assert.rejects(allPages(list), /page failed/)
  await wait(60)
  assert.ok(seen.pages.length < 12, `asked for ${seen.pages.length} pages`)
  await assert.rejects(allPages(async () => ({ success: false, error: { message: 'No access' } })), /No access/)
})
