<script setup lang="ts">
import { Boxes, Plus, Trash2, X } from 'lucide-vue-next'
import { kitPrice } from '@/services/quotePricing'
import type { PriceBookEntry, PriceBookKit } from '@/types'

// Kits are edited with the price book and saved with it, so an item and the
// kits using it always change together.
const props = defineProps<{ entries: PriceBookEntry[] }>()
const kits = defineModel<PriceBookKit[]>({ required: true })

type Kind = 'product' | 'service' | 'recurring'
const keyOf = (kind: string | undefined, id: string) => `${kind ?? 'product'}:${id}`
const entryFor = (item: { kind: string; itemId: string }) => props.entries.find(e => keyOf(e.kind, e.productId) === keyOf(item.kind, item.itemId))
const choices = (kit: PriceBookKit) => props.entries.filter(e => !kit.items.some(i => keyOf(i.kind, i.itemId) === keyOf(e.kind, e.productId)))
const money = (value: number) => value.toLocaleString('en-SA', { minimumFractionDigits: 2, maximumFractionDigits: 2 })

function addKit() { kits.value.push({ name: '', items: [] }) }
function addItem(kit: PriceBookKit, event: Event) {
  const select = event.target as HTMLSelectElement
  const entry = props.entries.find(e => keyOf(e.kind, e.productId) === select.value)
  if (entry) kit.items.push({ kind: (entry.kind ?? 'product') as Kind, itemId: entry.productId, quantity: 1 })
  select.value = ''
}
</script>

<template>
  <section class="card kits" aria-label="Kits">
    <header class="kits-head">
      <div>
        <h3 class="kits-title"><Boxes :size="16" /> Kits <span class="kits-count">{{ kits.length }}</span></h3>
        <p class="kits-hint">Group items from this price list. Adding a kit to a quote adds every item at the prices above.</p>
      </div>
      <button type="button" class="btn btn-secondary btn-sm" :disabled="!entries.length" @click="addKit"><Plus :size="14" /> New kit</button>
    </header>
    <p v-if="!entries.length" class="kits-empty">Add items to the price list first.</p>
    <article v-for="(kit, index) in kits" :key="kit.id ?? index" class="kit">
      <div class="kit-head">
        <input v-model="kit.name" type="text" class="form-input kit-name" maxlength="200" placeholder="Kit name, e.g. Branch entrance" :aria-label="`Name of kit ${index + 1}`" />
        <span class="kit-total">SAR {{ money(kitPrice(kit, entries)) }} <small>per kit</small></span>
        <button type="button" class="btn btn-ghost btn-icon btn-sm" :aria-label="`Delete kit ${kit.name || index + 1}`" title="Delete kit" @click="kits.splice(index, 1)"><Trash2 :size="14" /></button>
      </div>
      <table v-if="kit.items.length" class="table table-compact">
        <thead><tr><th>SKU</th><th>Item</th><th class="text-right">Price</th><th class="kit-qty">Qty</th><th class="text-right">Total</th><th class="kit-remove"></th></tr></thead>
        <tbody>
          <tr v-for="(item, i) in kit.items" :key="keyOf(item.kind, item.itemId)">
            <td class="text-mono text-xs">{{ entryFor(item)?.productSku }}</td>
            <td>{{ entryFor(item)?.productName ?? 'Not in this list' }}</td>
            <td class="text-right whitespace-nowrap">SAR {{ money(entryFor(item)?.customPrice ?? 0) }}</td>
            <td class="kit-qty"><input v-model.number="item.quantity" type="number" min="0.01" step="1" class="form-input" :aria-label="`Quantity of ${entryFor(item)?.productName}`" /></td>
            <td class="text-right whitespace-nowrap">SAR {{ money((entryFor(item)?.customPrice ?? 0) * (item.quantity || 0)) }}</td>
            <td class="kit-remove"><button type="button" class="btn btn-ghost btn-icon btn-sm" title="Remove from kit" :aria-label="`Remove ${entryFor(item)?.productName} from kit`" @click="kit.items.splice(i, 1)"><X :size="14" /></button></td>
          </tr>
        </tbody>
      </table>
      <select class="form-select kit-add" :disabled="!choices(kit).length" :aria-label="`Add an item to ${kit.name || 'this kit'}`" @change="addItem(kit, $event)">
        <option value="">{{ choices(kit).length ? 'Add an item from this price list…' : 'Every item is already in this kit' }}</option>
        <option v-for="entry in choices(kit)" :key="entry.id" :value="keyOf(entry.kind, entry.productId)">{{ entry.productSku }} · {{ entry.productName }}</option>
      </select>
    </article>
  </section>
</template>

<style scoped>
.kits { padding: var(--space-4) var(--space-5); }
.kits-head { display: flex; align-items: flex-start; justify-content: space-between; gap: var(--space-3); }
.kits-title { display: flex; align-items: center; gap: var(--space-2); margin: 0; font-size: var(--text-base); font-weight: 600; color: var(--color-neutral-900); }
.kits-count { padding: 0 6px; border-radius: var(--radius-full); background: var(--color-neutral-100); color: var(--color-neutral-600); font-size: var(--text-xs); }
.kits-hint, .kits-empty { margin: 4px 0 0; font-size: var(--text-sm); color: var(--color-neutral-500); }
.kit { margin-top: var(--space-4); padding: var(--space-3); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-lg); overflow-x: auto; }
.kit-head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); margin-bottom: var(--space-2); }
.kit-name { flex: 1 1 200px; font-weight: 600; }
.kit-total { font-family: var(--font-mono); font-size: var(--text-sm); color: var(--color-neutral-800); white-space: nowrap; }
.kit-total small { color: var(--color-neutral-500); }
.kit-qty { width: 90px; }
.kit-remove { width: 40px; }
.kit-add { margin-top: var(--space-2); max-width: 420px; }
</style>
