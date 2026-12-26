import type { ApiResponse, PaginationParams } from './http'
// Below the browser's six connections per server, so other requests still get through.
const PARALLEL_PAGES = 4
// Existing tables filter locally. Fetch all pages until server-driven table
// pagination replaces them, rather than silently hiding records after page 1.
export async function allPages<T>(list: (params?: PaginationParams) => Promise<ApiResponse<T[]>>, params: PaginationParams = {}): Promise<T[]> {
  const load = async (page: number) => {
    const response = await list({ ...params, page, limit: 100 })
    if (!response.success) throw new Error(response.error?.message ?? 'Unable to load records')
    return response
  }
  const first = await load(1)
  const pages: T[][] = [first.data ?? []]
  let total = first.meta?.totalPages ?? 1
  let next = 2
  let failed = false
  async function worker() {
    while (!failed && next <= total) {
      const page = next++
      try {
        const response = await load(page)
        pages[page - 1] = response.data ?? []
        // Records added meanwhile can add a page.
        total = Math.max(total, response.meta?.totalPages ?? 1)
      } catch (e) {
        failed = true
        throw e
      }
    }
  }
  await Promise.all(Array.from({ length: Math.min(PARALLEL_PAGES, total - 1) }, worker))
  return pages.flat()
}
