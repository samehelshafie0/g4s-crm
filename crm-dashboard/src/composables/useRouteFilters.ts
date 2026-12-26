import { watch, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

/**
 * Lets a link open a list already filtered, e.g. `/quotes?status=sent`. Filters
 * the link does not name are cleared, and the query is then dropped so that the
 * same link works again after the user changes the filters by hand.
 */
export function useRouteFilters(filters: Record<string, Ref<string>>) {
  const route = useRoute()
  const router = useRouter()
  watch(() => route.query, query => {
    if (!Object.keys(filters).some(key => typeof query[key] === 'string')) return
    const rest = { ...query }
    for (const [key, filter] of Object.entries(filters)) {
      filter.value = typeof query[key] === 'string' ? query[key] : ''
      delete rest[key]
    }
    void router.replace({ path: route.path, query: rest })
  }, { immediate: true })
}
