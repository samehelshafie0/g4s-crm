<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Upload, FileSpreadsheet, FileText, AlertTriangle, CheckCircle2, RotateCcw } from 'lucide-vue-next'
import AppDialog from '@/components/shared/AppDialog.vue'
import { productsService, manufacturersService, exchangeRatesService } from '@/services'
import { pdfExtractService } from '@/services/products.service'
import { allPages } from '@/services/collections'
import { errorMessage } from '@/services/payload'
import { useAuthStore } from '@/stores/auth'
import { findMissingMasters, matchManufacturers, sameMaster, suggestCode } from '@/services/catalogMasters'
import {
  parseFile,
  parseCSVText,
  parseRowMatrix,
  parseWorkbook,
  getMappedValue,
  getMappedNumber,
  getMappedInt,
  type ParseResult,
} from '@/utils/fileParser'
import type { Currency, Manufacturer } from '@/types'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ 'update:open': [value: boolean]; imported: [] }>()

type Step = 'upload' | 'review' | 'done'
const step = ref<Step>('upload')
const busy = ref(false)
const error = ref('')

// ── Parsing ──────────────────────────────────────────────────
const fileName = ref('')
const pasteText = ref('')
// A workbook's sheets are reviewed together; other files have one unnamed sheet.
interface Sheet { name: string; result: ParseResult; include: boolean; priced: number }
const sheets = ref<Sheet[]>([])
const mappedSheet = ref(0)
const parsed = computed(() => sheets.value[mappedSheet.value]?.result)

interface Draft {
  vendorName: string
  manufacturerName: string
  categoryName: string
  currency: string
  fxRate: number | undefined
  include: boolean
  sheet: number
  sku: string
  name: string
  description: string
  unitCost: number
  qty: number
  leadTimeDays: number
}

const drafts = ref<Draft[]>([])

function readDrafts(result: ParseResult, sheet: number): Draft[] {
  const { headers, mappedColumns } = result
  return result.rows
    .map(row => ({
      include: true,
      sheet,
      vendorName: getMappedValue(row, 'vendorName', headers, mappedColumns).trim(),
      manufacturerName: getMappedValue(row, 'manufacturer', headers, mappedColumns).trim(),
      categoryName: getMappedValue(row, 'category', headers, mappedColumns).trim(),
      currency: getMappedValue(row, 'currency', headers, mappedColumns).trim().toUpperCase(),
      fxRate: getMappedValue(row, 'fxRate', headers, mappedColumns).trim() ? getMappedNumber(row, 'fxRate', headers, mappedColumns) : undefined,
      sku: getMappedValue(row, 'sku', headers, mappedColumns).trim(),
      name: getMappedValue(row, 'name', headers, mappedColumns).trim(),
      description: getMappedValue(row, 'name', headers, mappedColumns).trim(),
      unitCost: getMappedNumber(row, 'unitCost', headers, mappedColumns),
      qty: getMappedInt(row, 'qty', headers, mappedColumns),
      leadTimeDays: getMappedInt(row, 'leadTimeDays', headers, mappedColumns),
    }))
    // A row with no part number or no price is not something we can cost.
    .filter(d => d.sku || d.name)
    .map(d => ({ ...d, include: Boolean(d.sku && d.name && d.unitCost > 0) }))
}

// A sheet with no priced rows (a cover page, terms) starts left out, but stays
// listed so that it can be mapped and included.
function review(parts: { name: string; result: ParseResult }[]) {
  const read = parts.map(part => ({ ...part, priced: pricedRows(part.result) }))
  const anyPriced = read.some(part => part.priced > 0)
  sheets.value = read.map(part => ({ ...part, include: part.result.rows.length > 0 && (part.priced > 0 || !anyPriced) }))
  mappedSheet.value = Math.max(0, sheets.value.findIndex(sheet => sheet.include))
  drafts.value = sheets.value.flatMap((sheet, index) => readDrafts(sheet.result, index))
  shownRows.value = rowStep
  step.value = 'review'
}

// Very long price lists are drawn in steps so that the review stays quick.
const rowStep = 300
const shownRows = ref(rowStep)
const activeDrafts = computed(() => drafts.value.filter(d => sheets.value[d.sheet]?.include))
const multiSheet = computed(() => sheets.value.length > 1)

/**
 * A PDF can be read two ways and neither wins on every layout: the server's
 * table finder recovers files the browser cannot see at all, while the browser's
 * text grouping handles some price lists better. Both readings are offered and
 * the one yielding the most priced rows is shown first.
 */
interface Reading { label: string; result: ParseResult; priced: number }

const readings = ref<Reading[]>([])
const activeReading = ref(0)

function pricedRows(result: ParseResult): number {
  return result.rows.filter(
    row => getMappedNumber(row, 'unitCost', result.headers, result.mappedColumns) > 0,
  ).length
}

function useReading(index: number) {
  const reading = readings.value[index]
  if (!reading) return
  activeReading.value = index
  review([{ name: '', result: reading.result }])
}

async function readFile(file?: File) {
  if (!file) return
  error.value = ''
  busy.value = true
  fileName.value = file.name
  readings.value = []
  activeReading.value = 0
  try {
    const candidates: Reading[] = []

    if (/\.pdf$/i.test(file.name)) {
      // Ask the server and the browser independently; a failure in either is not fatal.
      const [server, browser] = await Promise.allSettled([pdfExtractService.tables(file), parseFile(file)])
      if (server.status === 'fulfilled') {
        server.value.data.tables.forEach(table => {
          const result = parseRowMatrix(table.rows)
          if (result.rows.length) {
            candidates.push({ label: `Table on page ${table.page}`, result, priced: pricedRows(result) })
          }
        })
      }
      if (browser.status === 'fulfilled' && !('error' in browser.value) && browser.value.result.rows.length) {
        const result = browser.value.result
        candidates.push({ label: 'Whole-document text', result, priced: pricedRows(result) })
      }
      if (!candidates.length) {
        const reason = server.status === 'rejected' ? errorMessage(server.reason) : ''
        // A PDF that yielded no text at all is almost always a scan; a server
        // error is a different problem and must not be reported as one.
        const noText = server.status === 'fulfilled' || /no text|no priced table|scan/i.test(reason)
        error.value = noText
          ? 'No text could be read from this PDF, so it is most likely a scan. Attach it to the record and enter the lines by hand, or paste them below.'
          : `${reason} Paste the rows below, or use the Excel template.`
        return
      }
    } else if (/\.(xlsx|xls|xlsb|xlsm|ods)$/i.test(file.name)) {
      const parts = await parseWorkbook(file).catch(() => [])
      if (!parts.some(part => part.result.rows.length)) {
        error.value = 'No product rows could be read from this workbook. Paste the rows below, or use the Excel template.'
        return
      }
      review(parts)
      return
    } else {
      const out = await parseFile(file)
      if ('error' in out) {
        error.value = `${out.error} Paste the rows below, or use the Excel template.`
        return
      }
      candidates.push({ label: file.name, result: out.result, priced: pricedRows(out.result) })
    }

    candidates.sort((a, b) => b.priced - a.priced)
    readings.value = candidates
    useReading(0)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}

function onFileChosen(event: Event) {
  const input = event.target as HTMLInputElement
  void readFile(input.files?.[0])
  input.value = ''
}

function usePastedText() {
  if (!pasteText.value.trim()) return
  const result = parseCSVText(pasteText.value)
  if (!result.rows.length) {
    error.value = 'No rows could be read from the pasted text. Include a header row such as: Part Number, Description, Price.'
    return
  }
  fileName.value = fileName.value || 'Pasted rows'
  review([{ name: '', result }])
}

async function downloadTemplateFile() {
  error.value = ''
  try {
    await productsService.downloadImportTemplate()
  } catch (e) {
    error.value = errorMessage(e)
  }
}

// ── Import settings ──────────────────────────────────────────
const manufacturers = ref<Manufacturer[]>([])
const rates = ref<Record<string, number>>({})

const settings = ref({
  vendorName: '',
  manufacturerId: '',
  categoryId: '',
  source: 'vendor-catalog' as 'vendor-catalog' | 'supplier-quote',
  productType: 'import' as 'import' | 'local',
  originCurrency: 'USD' as Currency,
  fxRate: 3.75,
  freightPercent: 4,
  customsPercent: 5,
  clearancePercent: 1.5,
  targetMarginPercent: 30,
  updateExisting: true,
})

const categories = computed(
  () => manufacturers.value.find(m => m.id === settings.value.manufacturerId)?.categories ?? [],
)

const mappingFields = [
  ['sku', 'Part number'], ['name', 'Description'], ['unitCost', 'Unit cost'],
  ['vendorName', 'Vendor'], ['manufacturer', 'Manufacturer'], ['category', 'Category'],
  ['currency', 'Currency'], ['fxRate', 'Rate to SAR'], ['leadTimeDays', 'Lead time'],
] as const

function applyMapping() {
  const sheet = sheets.value[mappedSheet.value]
  if (!sheet) return
  sheet.priced = pricedRows(sheet.result)
  sheet.include = true
  const index = mappedSheet.value
  drafts.value = sheets.value.flatMap((_, i) => i === index ? readDrafts(sheet.result, i) : drafts.value.filter(d => d.sheet === i))
}

function rowCurrency(row: Draft) { return row.currency || settings.value.originCurrency }
function rowRate(row: Draft) {
  if (rowCurrency(row) === 'SAR') return 1
  return typeof row.fxRate === 'number' ? row.fxRate : (rowCurrency(row) === settings.value.originCurrency ? settings.value.fxRate : 0)
}

watch(() => settings.value.manufacturerId, () => { settings.value.categoryId = '' })

watch(() => settings.value.originCurrency, currency => {
  if (currency === 'SAR') { settings.value.fxRate = 1; settings.value.productType = 'local'; return }
  settings.value.productType = 'import'
  const rate = rates.value[currency]
  if (rate) settings.value.fxRate = rate
})

async function loadReferenceData() {
  try {
    const [mfrs, fx] = await Promise.all([
      allPages(manufacturersService.list),
      exchangeRatesService.list(),
    ])
    manufacturers.value = mfrs
    rates.value = Object.fromEntries(fx.data.map(r => [r.fromCurrency, r.currentRate]))
    const rate = rates.value[settings.value.originCurrency]
    if (rate) settings.value.fxRate = rate
  } catch (e) {
    error.value = errorMessage(e)
  }
}

watch(() => props.open, open => { if (open) { reset(); void loadReferenceData() } })

// ── Costing preview, mirroring the server's calculation ──────
function landedCost(row: Draft): number {
  const base = row.unitCost * rowRate(row)
  const s = settings.value
  return base * (1 + (s.freightPercent + s.customsPercent + s.clearancePercent) / 100)
}

function sellingPrice(row: Draft): number {
  return landedCost(row) / (1 - settings.value.targetMarginPercent / 100)
}

function money(value: number): string {
  return value.toLocaleString('en-GB', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

const selected = computed(() => activeDrafts.value.filter(d => d.include && d.sku && d.name))
const maxRows = 2000
// The same part number on two sheets is imported once, from the first of them.
const repeated = computed(() => {
  const seen = new Set<string>()
  const twice = new Set<string>()
  for (const { sku } of selected.value) { const key = sku.toUpperCase(); if (seen.has(key)) twice.add(sku); seen.add(key) }
  return [...twice]
})
const unusable = computed(() => activeDrafts.value.filter(d => !d.sku || !d.name || d.unitCost <= 0).length)
// ── Manufacturers and categories named in the file but not in the catalog ──
const auth = useAuthStore()
const canAddMasters = computed(() => auth.can('manufacturers:create') && auth.can('manufacturers:update'))
const missing = computed(() => findMissingMasters(selected.value, manufacturers.value, settings.value.manufacturerId))
const hasMissing = computed(() => missing.value.manufacturers.length + missing.value.categories.length > 0)

function isNewManufacturer(row: Draft) {
  return !!row.manufacturerName && matchManufacturers(manufacturers.value, row.manufacturerName).length === 0
}
function rowManufacturer(row: Draft) {
  if (row.manufacturerName) return matchManufacturers(manufacturers.value, row.manufacturerName)[0]?.name ?? row.manufacturerName
  return manufacturers.value.find(m => m.id === settings.value.manufacturerId)?.name ?? ''
}
function isNewCategory(row: Draft) {
  if (!row.categoryName) return false
  const owner = rowManufacturer(row)
  return missing.value.categories.some(c => sameMaster(c.manufacturer, owner) && sameMaster(c.category, row.categoryName))
}

const addingMasters = ref(false)
// Adds the new manufacturers, then the new categories under them, and reloads
// the lists so the review shows them as matched.
async function addMissingMasters() {
  if (!canAddMasters.value || addingMasters.value) return
  addingMasters.value = true
  error.value = ''
  try {
    const codes = manufacturers.value.map(m => m.code)
    for (const name of missing.value.manufacturers) {
      const code = suggestCode(name, codes)
      codes.push(code)
      const created = (await manufacturersService.create({ name, code, vendorType: 'manufacturer', isActive: true })).data
      manufacturers.value.push({ ...created, categories: created.categories ?? [] })
    }
    for (const { manufacturer, category } of missing.value.categories) {
      const owner = matchManufacturers(manufacturers.value, manufacturer)[0]
      if (!owner) continue
      const created = (await manufacturersService.addCategory(owner.id, { name: category })).data
      owner.categories = [...(owner.categories ?? []), created]
    }
    manufacturers.value = await allPages(manufacturersService.list)
  } catch (e) {
    error.value = errorMessage(e)
    manufacturers.value = await allPages(manufacturersService.list).catch(() => manufacturers.value)
  } finally {
    addingMasters.value = false
  }
}

const importIssues = computed(() => selected.value.flatMap(row => {
  const reasons = []
  if (!(row.vendorName || settings.value.vendorName).trim()) reasons.push('vendor missing')
  if (!['SAR', 'USD', 'EUR', 'GBP', 'AED', 'CNY'].includes(rowCurrency(row))) reasons.push('unsupported currency')
  if (!(rowRate(row) > 0)) reasons.push('rate to SAR missing')
  if (!Number.isFinite(row.unitCost) || row.unitCost < 0) reasons.push('invalid cost')
  if (row.categoryName && !row.manufacturerName && !settings.value.manufacturerId) reasons.push('category needs a manufacturer')
  return reasons.length ? [`${row.sku}: ${reasons.join(', ')}`] : []
}))
const blocked = computed(() => selected.value.length > maxRows || importIssues.value.length > 0 || hasMissing.value || missing.value.ambiguous.length > 0)

// ── Import ───────────────────────────────────────────────────
interface Outcome { sku: string; status: string; reason?: string; landedCostSAR?: number; sellingPrice?: number }
const result = ref<{ created: number; updated: number; skipped: number; failed: number; rows: Outcome[] } | null>(null)

async function runImport() {
  if (!selected.value.length || blocked.value) return
  busy.value = true
  error.value = ''
  try {
    const response = await productsService.importProducts({
      vendorName: settings.value.vendorName.trim(),
      manufacturerId: settings.value.manufacturerId || undefined,
      categoryId: settings.value.categoryId || undefined,
      sourceRef: fileName.value,
      source: settings.value.source,
      productType: settings.value.productType,
      originCurrency: settings.value.originCurrency,
      fxRate: settings.value.fxRate,
      freightPercent: settings.value.freightPercent,
      customsPercent: settings.value.customsPercent,
      clearancePercent: settings.value.clearancePercent,
      targetMarginPercent: settings.value.targetMarginPercent,
      updateExisting: settings.value.updateExisting,
      rows: selected.value.map(d => ({
        sku: d.sku,
        vendorName: d.vendorName || undefined,
        manufacturerName: d.manufacturerName || undefined,
        categoryName: d.categoryName || undefined,
        currency: d.currency as Currency || undefined,
        fxRate: rowRate(d),
        name: d.name.slice(0, 255),
        description: d.description,
        unitCost: d.unitCost,
        qty: d.qty,
        leadTimeDays: d.leadTimeDays,
      })),
    })
    result.value = response.data
    step.value = 'done'
    emit('imported')
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}

function reset() {
  step.value = 'upload'
  error.value = ''
  fileName.value = ''
  pasteText.value = ''
  sheets.value = []
  mappedSheet.value = 0
  shownRows.value = rowStep
  drafts.value = []
  readings.value = []
  activeReading.value = 0
  result.value = null
}

function close() {
  if (!busy.value) emit('update:open', false)
}
</script>

<template>
  <AppDialog
    :open="open"
    :busy="busy"
    wide
    title="Import products from a vendor file"
    @update:open="emit('update:open', $event)"
  >
    <p v-if="error" class="imp-error" role="alert"><AlertTriangle :size="15" /> {{ error }}</p>

    <!-- Step 1: choose a file -->
    <div v-if="step === 'upload'" class="imp-step">
      <p class="imp-lead">
        Upload the price list or quotation the vendor sent. Excel, CSV and text-based PDF are read
        directly; the part number, description and price columns are detected automatically.
      </p>

      <label class="imp-drop">
        <input type="file" accept=".xlsx,.xls,.xlsb,.xlsm,.ods,.csv,.tsv,.txt,.pdf" class="imp-file" @change="onFileChosen" />
        <Upload :size="22" />
        <span class="imp-drop-main">{{ busy ? 'Reading the file…' : 'Choose a vendor file' }}</span>
        <span class="imp-drop-sub">XLSX · XLS · CSV · PDF</span>
      </label>

      <div class="imp-alt">
        <span class="imp-alt-label">Or paste rows copied from the vendor's sheet</span>
        <textarea
          id="import-paste"
          v-model="pasteText"
          class="form-textarea"
          rows="4"
          placeholder="Part Number, Description, Price&#10;DS-2CD2143G2-I, 4 MP dome camera, 78.00"
        />
        <div class="imp-alt-actions">
          <button type="button" class="btn btn-sm" :disabled="!pasteText.trim()" @click="usePastedText">Read pasted rows</button>
          <button type="button" class="btn btn-ghost btn-sm" @click="downloadTemplateFile">
            <FileSpreadsheet :size="14" /> Download the Excel template
          </button>
        </div>
      </div>
    </div>

    <!-- Step 2: settings and review -->
    <div v-else-if="step === 'review'" class="imp-step">
      <div class="imp-source">
        <FileText :size="15" />
        <span>{{ fileName }}</span>
        <span class="imp-source-meta">{{ activeDrafts.length }} rows<template v-if="multiSheet"> from {{ sheets.filter(s => s.include).length }} of {{ sheets.length }} sheets</template></span>
        <button type="button" class="btn btn-ghost btn-sm" @click="reset"><RotateCcw :size="13" /> Choose another file</button>
      </div>

      <div v-if="readings.length > 1" class="imp-tables">
        <span class="imp-alt-label">This file was read {{ readings.length }} ways — pick the one that looks right</span>
        <div class="imp-table-picker">
          <button
            v-for="(reading, index) in readings"
            :key="index"
            type="button"
            class="imp-table-btn"
            :class="{ 'imp-table-btn--active': index === activeReading }"
            @click="useReading(index)"
          >
            {{ reading.label }} · {{ reading.priced }} priced
          </button>
        </div>
      </div>

      <fieldset v-if="multiSheet" class="imp-tables imp-sheets">
        <legend class="imp-alt-label">Sheets in this file — ticked sheets are shown together below</legend>
        <div class="imp-table-picker">
          <label v-for="(sheet, index) in sheets" :key="index" class="imp-table-btn imp-sheet" :class="{ 'imp-table-btn--active': sheet.include }">
            <input v-model="sheet.include" type="checkbox" :disabled="!sheet.result.rows.length" />
            {{ sheet.name }} · {{ sheet.result.rows.length ? `${sheet.priced} of ${sheet.result.rows.length} priced` : 'no rows' }}
          </label>
        </div>
      </fieldset>

      <details v-if="parsed">
        <summary>Check or change column mapping</summary>
        <label v-if="multiSheet" class="imp-field imp-map-sheet">Sheet
          <select v-model="mappedSheet" class="select form-select">
            <option v-for="(sheet, index) in sheets" :key="index" :value="index" :disabled="!sheet.result.rows.length">{{ sheet.name }}</option>
          </select>
        </label>
        <div class="imp-grid">
          <label v-for="[field, label] in mappingFields" :key="field" class="imp-field">{{ label }} column
            <select v-model="parsed.mappedColumns[field]" class="select form-select">
              <option :value="-1">Not in this file</option>
              <option v-for="(header, index) in parsed.headers" :key="index" :value="index">{{ header }}</option>
            </select>
          </label>
        </div>
        <button type="button" class="btn btn-sm" @click="applyMapping">Apply mapping and reread rows</button>
        <p class="imp-lead">Re-reading replaces edits to {{ multiSheet ? "this sheet's rows" : 'the rows' }} in the review below.</p>
      </details>

      <p class="imp-lead">File defaults apply to blank row fields. Manufacturer and category names are matched to the catalog; new ones are listed below to add before importing. This imports catalog products and prices; inventory is added through receiving.</p>

      <div class="imp-grid">
        <label class="imp-field">Default vendor or supplier
          <input v-model.trim="settings.vendorName" class="input form-input" maxlength="255" required placeholder="Ingram Micro" />
        </label>
        <label class="imp-field">This file is a
          <select v-model="settings.source" class="select form-select">
            <option value="vendor-catalog">Price list</option>
            <option value="supplier-quote">Quotation</option>
          </select>
        </label>
        <label class="imp-field">Manufacturer
          <select v-model="settings.manufacturerId" class="select form-select">
            <option value="">Not set</option>
            <option v-for="m in manufacturers" :key="m.id" :value="m.id">{{ m.name }} ({{ m.code }})</option>
          </select>
        </label>
        <label class="imp-field">Category
          <select v-model="settings.categoryId" class="select form-select" :disabled="!categories.length">
            <option value="">Not set</option>
            <option v-for="cat in categories" :key="cat.id" :value="cat.id">{{ cat.name }}</option>
          </select>
        </label>
        <label class="imp-field">Prices are in
          <select v-model="settings.originCurrency" class="select form-select">
            <option v-for="cur in ['SAR', 'USD', 'EUR', 'GBP', 'AED', 'CNY']" :key="cur" :value="cur">{{ cur }}</option>
          </select>
        </label>
        <label class="imp-field">Rate to SAR
          <input v-model.number="settings.fxRate" class="input form-input" type="number" min="0.000001" step="0.000001" :disabled="settings.originCurrency === 'SAR'" />
        </label>
        <label class="imp-field">Freight %
          <input v-model.number="settings.freightPercent" class="input form-input" type="number" min="0" max="100" step="0.1" />
        </label>
        <label class="imp-field">Customs %
          <input v-model.number="settings.customsPercent" class="input form-input" type="number" min="0" max="100" step="0.1" />
        </label>
        <label class="imp-field">Clearance %
          <input v-model.number="settings.clearancePercent" class="input form-input" type="number" min="0" max="100" step="0.1" />
        </label>
        <label class="imp-field">Target margin %
          <input v-model.number="settings.targetMarginPercent" class="input form-input" type="number" min="0" max="99" step="0.1" />
        </label>
        <label class="imp-check">
          <input v-model="settings.updateExisting" type="checkbox" />
          Refresh part numbers already in the catalog
        </label>
      </div>

      <p v-if="unusable" class="imp-note">
        {{ unusable }} of {{ activeDrafts.length }} rows have no part number, description or price and start unticked.
        Fill them in below or leave them out.
      </p>

      <div v-if="hasMissing || missing.ambiguous.length" class="imp-masters" role="alert">
        <p v-if="missing.manufacturers.length"><strong>New manufacturers in this file:</strong> {{ missing.manufacturers.join(', ') }}</p>
        <p v-if="missing.categories.length"><strong>New categories:</strong> {{ missing.categories.map(c => `${c.manufacturer} › ${c.category}`).join(', ') }}</p>
        <p v-if="missing.ambiguous.length"><strong>Matches more than one manufacturer:</strong> {{ missing.ambiguous.join(', ') }} — use the manufacturer's code instead.</p>
        <template v-if="hasMissing">
          <button v-if="canAddMasters" type="button" class="btn btn-sm btn-primary" :disabled="addingMasters" @click="addMissingMasters">
            {{ addingMasters ? 'Adding…' : 'Add them to the catalog' }}
          </button>
          <p v-else class="imp-masters-hint">Ask an administrator or procurement manager to add them under Manufacturers, or change these rows to existing names.</p>
          <p class="imp-masters-hint">Check the spelling first: a near-duplicate of an existing manufacturer should be corrected in the row instead.</p>
        </template>
      </div>

      <p v-if="selected.length > maxRows" class="imp-note" role="alert">{{ selected.length }} rows are ticked; at most {{ maxRows }} can be imported at a time. Untick some sheets and import them afterwards.</p>
      <p v-if="repeated.length" class="imp-note">{{ repeated.length }} part number{{ repeated.length === 1 ? ' is' : 's are' }} listed more than once; only the first row of each is imported: {{ repeated.slice(0, 5).join(', ') }}{{ repeated.length > 5 ? '…' : '' }}</p>
      <p v-if="importIssues.length" class="imp-note" role="alert">{{ importIssues.slice(0, 5).join(' · ') }}</p>
      <datalist id="imp-manufacturers">
        <option v-for="m in manufacturers" :key="m.id" :value="m.name">{{ m.code }}</option>
      </datalist>
      <div class="table-container imp-table">
        <table class="table">
          <thead>
            <tr>
              <th class="imp-tick"><span class="sr-only">Include</span></th>
              <th v-if="multiSheet">Sheet</th>
              <th>Part number</th>
              <th>Description</th>
              <th>Vendor</th><th>Manufacturer</th><th>Category</th><th>Currency</th><th>Rate to SAR</th>
              <th class="text-right">Unit cost</th>
              <th class="text-right">Landed (SAR)</th>
              <th class="text-right">Sell (SAR)</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, index) in activeDrafts.slice(0, shownRows)" :key="index" :class="{ 'imp-row--off': !row.include }">
              <td><input v-model="row.include" type="checkbox" :aria-label="`Include ${row.sku || 'row ' + (index + 1)}`" /></td>
              <td v-if="multiSheet" class="imp-sheet-name">{{ sheets[row.sheet]?.name }}</td>
              <td><input v-model.trim="row.sku" :aria-label="`Part number for row ${index + 1}`" class="input form-input imp-cell imp-cell--sku" maxlength="100" /></td>
              <td><input v-model.trim="row.name" :aria-label="`Description for ${row.sku}`" class="input form-input imp-cell" maxlength="255" /></td>
              <td><input v-model.trim="row.vendorName" :aria-label="`Vendor for ${row.sku}`" class="input form-input imp-cell" :placeholder="settings.vendorName || 'Required'" /></td>
              <td><input v-model.trim="row.manufacturerName" :aria-label="`Manufacturer for ${row.sku}`" list="imp-manufacturers" class="input form-input imp-cell" :class="{ 'imp-cell--new': isNewManufacturer(row) }" :title="isNewManufacturer(row) ? 'Not in the catalog yet' : undefined" placeholder="File default" /></td>
              <td><input v-model.trim="row.categoryName" :aria-label="`Category for ${row.sku}`" class="input form-input imp-cell" :class="{ 'imp-cell--new': isNewCategory(row) }" :title="isNewCategory(row) ? 'Not in the catalog yet' : undefined" placeholder="File default" /></td>
              <td><select v-model="row.currency" :aria-label="`Currency for ${row.sku}`" class="select form-select imp-cell"><option value="">{{ settings.originCurrency }} (default)</option><option v-for="cur in ['SAR', 'USD', 'EUR', 'GBP', 'AED', 'CNY']" :key="cur">{{ cur }}</option></select></td>
              <td><input v-model.number="row.fxRate" :aria-label="`Rate to SAR for ${row.sku}`" class="input form-input imp-cell" type="number" min="0.000001" step="0.000001" :disabled="rowCurrency(row) === 'SAR'" :placeholder="String(rowRate(row) || 'Required')" /></td>
              <td><input v-model.number="row.unitCost" :aria-label="`Unit cost for ${row.sku}`" class="input form-input imp-cell imp-cell--num" type="number" min="0" step="0.01" /></td>
              <td class="text-right num">{{ rowRate(row) ? money(landedCost(row)) : '—' }}</td>
              <td class="text-right num">{{ rowRate(row) ? money(sellingPrice(row)) : '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="activeDrafts.length > shownRows" class="imp-lead">
        Showing {{ shownRows }} of {{ activeDrafts.length }} rows. Every ticked row is imported, including those not shown.
        <button type="button" class="btn btn-ghost btn-sm" @click="shownRows += rowStep">Show more</button>
      </p>
    </div>

    <!-- Step 3: result -->
    <div v-else class="imp-step">
      <p class="imp-done"><CheckCircle2 :size="18" /> {{ result?.created }} created · {{ result?.updated }} updated · {{ result?.skipped }} skipped · {{ result?.failed }} failed</p>
      <div v-if="result?.rows.length" class="table-container imp-table">
        <table class="table">
          <thead><tr><th>Part number</th><th>Result</th><th class="text-right">Landed (SAR)</th><th class="text-right">Sell (SAR)</th></tr></thead>
          <tbody>
            <tr v-for="row in result.rows" :key="row.sku + row.status">
              <td class="text-mono">{{ row.sku }}</td>
              <td><span class="badge" :class="row.status === 'failed' ? 'badge-danger' : row.status === 'skipped' ? 'badge-neutral' : 'badge-success'">{{ row.status }}</span> <span class="imp-reason">{{ row.reason }}</span></td>
              <td class="text-right num">{{ row.landedCostSAR ? money(row.landedCostSAR) : '—' }}</td>
              <td class="text-right num">{{ row.sellingPrice ? money(row.sellingPrice) : '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <template #footer>
      <button v-if="step !== 'done'" type="button" class="btn" :disabled="busy" @click="close">Cancel</button>
      <button v-if="step === 'review'" type="button" class="btn btn-primary" :disabled="busy || !selected.length || blocked" @click="runImport">
        {{ busy ? 'Importing…' : `Import ${selected.length} product${selected.length === 1 ? '' : 's'}` }}
      </button>
      <button v-if="step === 'done'" type="button" class="btn" @click="reset">Import another file</button>
      <button v-if="step === 'done'" type="button" class="btn btn-primary" @click="close">Done</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.imp-sheets { border: 0; margin: 0; padding: 0; min-width: 0; }
.imp-sheets legend { padding: 0 0 var(--space-2); }
.imp-sheet { display: inline-flex; align-items: center; gap: 6px; }
.imp-sheet:has(input:disabled) { opacity: 0.6; cursor: default; }
.imp-map-sheet { max-width: 260px; margin: var(--space-2) 0; }
.imp-sheet-name { font-size: var(--text-xs); color: var(--color-neutral-600); white-space: nowrap; }
.imp-tables { display: flex; flex-direction: column; gap: var(--space-2); }
.imp-table-picker { display: flex; flex-wrap: wrap; gap: var(--space-2); }
.imp-table-btn { font-size: var(--text-xs); padding: 4px var(--space-3); border: 1px solid var(--color-neutral-300); border-radius: var(--radius-full); background: var(--content-surface); color: var(--color-neutral-700); cursor: pointer; }
.imp-table-btn--active { border-color: var(--color-primary); background: var(--color-primary-light); color: var(--color-primary-dark); }
.imp-step { display: flex; flex-direction: column; gap: var(--space-4); min-width: 0; }
.imp-lead { font-size: var(--text-sm); color: var(--color-neutral-600); max-width: 62ch; line-height: var(--leading-relaxed); }
.imp-error { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-sm); color: var(--color-danger-dark); background: var(--color-danger-light); padding: var(--space-2) var(--space-3); border-radius: var(--radius-md); margin-bottom: var(--space-3); }

.imp-drop { position: relative; display: flex; flex-direction: column; align-items: center; gap: var(--space-1); padding: var(--space-8); border: 1px dashed var(--color-neutral-300); border-radius: var(--radius-lg); cursor: pointer; color: var(--color-neutral-500); transition: border-color var(--transition-fast), background-color var(--transition-fast); }
.imp-drop:hover, .imp-drop:focus-within { border-color: var(--color-primary); background: var(--color-primary-50); }
.imp-file { position: absolute; inset: 0; opacity: 0; cursor: pointer; }
.imp-drop-main { font-size: var(--text-sm); font-weight: var(--font-medium); color: var(--color-neutral-800); }
.imp-drop-sub { font-size: var(--text-xs); }

.imp-alt { display: flex; flex-direction: column; gap: var(--space-2); }
.imp-alt-label { font-size: var(--text-xs); font-weight: var(--font-semibold); text-transform: uppercase; letter-spacing: 0.06em; color: var(--color-neutral-500); }
.imp-alt-actions { display: flex; gap: var(--space-2); flex-wrap: wrap; }

.imp-source { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-sm); color: var(--color-neutral-700); flex-wrap: wrap; }
.imp-source-meta { color: var(--color-neutral-500); font-size: var(--text-xs); }

.imp-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(170px, 1fr)); gap: var(--space-3); }
.imp-field { display: flex; flex-direction: column; gap: 4px; font-size: var(--text-xs); font-weight: var(--font-medium); color: var(--color-neutral-600); }
.imp-check { grid-column: 1 / -1; display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-sm); color: var(--color-neutral-700); }

.imp-note { font-size: var(--text-xs); color: var(--color-warning-dark); background: var(--color-warning-light); padding: var(--space-2) var(--space-3); border-radius: var(--radius-md); }
.imp-table { max-height: 360px; overflow: auto; }
.imp-tick { width: 32px; }
.imp-cell { width: 100%; min-width: 90px; font-size: var(--text-xs); padding: 4px 6px; }
.imp-cell--sku { font-family: var(--font-mono); min-width: 130px; }
.imp-cell--num { max-width: 110px; text-align: right; }
.imp-cell--new { border-color: var(--color-warning); background: var(--color-warning-light); }
.imp-masters { display: flex; flex-direction: column; align-items: flex-start; gap: var(--space-2); font-size: var(--text-sm); background: var(--color-warning-light); border: 1px solid var(--color-warning); padding: var(--space-3); border-radius: var(--radius-md); }
.imp-masters-hint { font-size: var(--text-xs); color: var(--color-neutral-600); }
.imp-row--off { opacity: 0.45; }
.num { font-variant-numeric: tabular-nums; }
.imp-reason { font-size: var(--text-xs); color: var(--color-neutral-500); }
.imp-done { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-sm); font-weight: var(--font-medium); color: var(--color-success-dark); }
.sr-only { position: absolute; width: 1px; height: 1px; padding: 0; margin: -1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; border: 0; }

@media (max-width: 640px) {
  .imp-step { min-width: 0; }
}
</style>
