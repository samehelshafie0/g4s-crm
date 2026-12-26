<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { AlertTriangle, Bell, CheckCircle2, CircleDot, Clock } from 'lucide-vue-next'
import { dashboardService } from '@/services'
import { describeNotifications, type NotificationItem } from '@/services/notifications'

const route = useRoute()
const items = ref<NotificationItem[]>([])
const open = ref(false)
const failed = ref(false)
const loaded = ref(false)
const root = ref<HTMLElement | null>(null)
const button = ref<HTMLButtonElement | null>(null)

const alerts = computed(() => describeNotifications(items.value))
const total = computed(() => alerts.value.reduce((sum, alert) => sum + alert.count, 0))
const label = computed(() => total.value ? `Notifications, ${total.value} need attention` : 'Notifications')
const icons = { action: CircleDot, warning: Clock, danger: AlertTriangle }

let loading = false
async function refresh() {
  if (loading) return
  loading = true
  try {
    items.value = (await dashboardService.notifications()).data
    failed.value = false
    loaded.value = true
  } catch {
    // The last known list stays; the panel says it may be out of date.
    failed.value = true
  } finally {
    loading = false
  }
}
function toggle() {
  open.value = !open.value
  if (open.value) void refresh()
}
function close() { open.value = false; button.value?.focus() }
const onPointer = (event: PointerEvent) => { if (open.value && !root.value?.contains(event.target as Node)) open.value = false }
const onVisible = () => { if (document.visibilityState === 'visible') void refresh() }

// Finished work leaves the list as the user moves on; the timer brings in what
// colleagues send while a page stays open.
watch(() => route.path, () => { open.value = false; void refresh() })
let timer: number | undefined
onMounted(() => {
  void refresh()
  timer = window.setInterval(onVisible, 60_000)
  document.addEventListener('pointerdown', onPointer)
  document.addEventListener('visibilitychange', onVisible)
})
onBeforeUnmount(() => {
  window.clearInterval(timer)
  document.removeEventListener('pointerdown', onPointer)
  document.removeEventListener('visibilitychange', onVisible)
})
</script>

<template>
  <div ref="root" class="bell" @keydown.escape="close">
    <button ref="button" type="button" class="btn btn-ghost btn-icon" :aria-label="label" :title="label" :aria-expanded="open" aria-controls="notification-panel" @click="toggle">
      <Bell :size="20" />
      <span v-if="total" class="bell-badge" aria-hidden="true">{{ total > 99 ? '99+' : total }}</span>
    </button>
    <section v-if="open" id="notification-panel" class="bell-panel" aria-label="Actions required">
      <h2 class="bell-title">Actions required</h2>
      <p v-if="failed" class="bell-note" role="status">Could not refresh just now. This list may be out of date.</p>
      <ul v-if="alerts.length" class="bell-list">
        <li v-for="alert in alerts" :key="alert.type">
          <RouterLink :to="alert.to" class="bell-item" @click="open = false">
            <component :is="icons[alert.severity] ?? CircleDot" :size="16" :class="`bell-icon bell-icon--${alert.severity}`" />
            <span>{{ alert.text }}</span>
          </RouterLink>
        </li>
      </ul>
      <p v-else-if="loaded" class="bell-empty"><CheckCircle2 :size="18" /> Nothing needs your attention.</p>
      <p v-else-if="!failed" class="bell-empty">Loading…</p>
    </section>
  </div>
</template>

<style scoped>
.bell { position: relative; }
.bell .btn { position: relative; }
.bell-badge { position: absolute; top: 0; right: 0; min-width: 17px; height: 17px; padding: 0 4px; border-radius: var(--radius-full); background: var(--color-danger); color: #fff; font-size: 10px; font-weight: 700; line-height: 17px; text-align: center; }
.bell-panel { position: absolute; top: calc(100% + 6px); right: 0; width: min(360px, calc(100vw - 24px)); max-height: 70vh; overflow-y: auto; background: var(--content-surface); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-lg); box-shadow: var(--shadow-lg); z-index: 200; }
.bell-title { margin: 0; padding: var(--space-3) var(--space-4); font-size: var(--text-sm); font-weight: 600; color: var(--color-neutral-900); border-bottom: 1px solid var(--color-neutral-200); }
.bell-list { list-style: none; margin: 0; padding: var(--space-1); }
.bell-item { display: flex; align-items: flex-start; gap: var(--space-3); padding: var(--space-3); border-radius: var(--radius-md); font-size: var(--text-sm); line-height: 1.4; color: var(--color-neutral-800); text-decoration: none; }
.bell-item:hover, .bell-item:focus-visible { background: var(--color-neutral-100); }
.bell-icon { flex-shrink: 0; margin-top: 2px; color: var(--color-primary); }
.bell-icon--warning { color: var(--color-warning); }
.bell-icon--danger { color: var(--color-danger); }
.bell-note, .bell-empty { display: flex; align-items: center; gap: var(--space-2); margin: 0; padding: var(--space-4); font-size: var(--text-sm); color: var(--color-neutral-600); }
@media (max-width: 768px) { .bell-panel { position: fixed; top: var(--header-height); right: 12px; } }
</style>
