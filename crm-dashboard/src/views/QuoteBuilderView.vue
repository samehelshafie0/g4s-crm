<script setup lang="ts">
import AppDialog from '@/components/shared/AppDialog.vue'
import QuoteAppendices from '@/components/QuoteAppendices.vue'
import QuoteSupplierQuotes, { type SupplierLine } from '@/components/QuoteSupplierQuotes.vue'
import type { SalePrice } from '@/services/customerPricing'
import ProductPriceHistoryDialog from '@/components/ProductPriceHistoryDialog.vue'
import RecordAttachments from '@/components/RecordAttachments.vue'
import { ref, computed, watch, reactive, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import {
  Save, Send, CheckCircle2, Printer, FileSpreadsheet, Search, X, Trash2,
  Plus, GripVertical, Package, Users, Wrench, ChevronDown, ChevronRight, Calendar,
  Building2, AlertCircle, CircleDot, ArrowLeft, RefreshCw, Eye, EyeOff,
  MessageSquare, Minus, Hash, Zap, FileText, Settings, Copy, MapPin, Clipboard,
  ShoppingCart, Truck, AlertTriangle, PackageCheck, History, DollarSign, Check, Lock, Boxes,
  PanelRightClose, PanelRightOpen, ChevronsDownUp, ChevronsUpDown,
} from 'lucide-vue-next'
import type { QuoteLineCategory, QuoteStatus, Currency, CustomerSite, FulfilmentSource, PriceBook, PriceBookKit } from '@/types'
import { useProcurementStore } from '@/stores/procurement'

import { quotesService, http, opportunitiesService } from '@/services'
import type { ApiResponse } from '@/services/http'
import { allPages } from '@/services/collections'
import type { BuilderQuote, BuilderInput, QuoteAppendix, QuoteVersion } from '@/services/workflowDtos'
import { priceBooksService } from '@/services'
import { errorMessage } from '@/services/payload'
import { useAuthStore } from '@/stores/auth'

import { priceForMargin, inPriceBook, priceFromSale, kitLines, kitPrice, quoteTotals } from '@/services/quotePricing'
import type { Team } from '@/types'
import { useFieldVisibility } from '@/composables/useFieldVisibility'
const visibleColumns = useFieldVisibility('crm-quote-columns', { cost: true, margin: true, discount: true, multiplier: true })
// Which side panels take room from the items table; remembered per browser.
const panels = useFieldVisibility('crm-quote-panels', { details: true, summary: true })
const teams = ref<Pick<Team, 'id' | 'name' | 'leaderId' | 'isActive'>[]>([])
const teamId = ref('')
const auth = useAuthStore()
const canSeeMargins = computed(() => auth.can('quotes:view-margins'))
const canPrice = computed(() => auth.can('quotes:pricing'))
const router = useRouter()
const route = useRoute()

function uid(): string { return Math.random().toString(36).slice(2, 11) }

function formatSAR(v: number): string {
  return (v ?? 0).toLocaleString('en-SA', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

function marginClass(pct: number): string {
  if (pct >= 25) return 'margin-high'
  if (pct >= 20) return 'margin-medium'
  return 'margin-low'
}

// ── Enums & Config ───────────────────────────────────────────
type ItemSource = 'product' | 'service' | 'recurring' | 'write-in'
type RowType = 'item' | 'heading' | 'comment' | 'subtotal' | 'discount'

const sourceLabels: Record<ItemSource, string> = { product: 'Product', service: 'Service', recurring: 'Recurring', 'write-in': 'Write-in' }
const sourceIcons = { product: Package, service: Users, recurring: RefreshCw, 'write-in': FileText } as const

const statusConfig: Record<QuoteStatus, { label: string; badge: string }> = {
  draft: { label: 'Draft', badge: 'badge-gray' },
  'pending-approval': { label: 'Pending Approval', badge: 'badge-warning' },
  approved: { label: 'Approved', badge: 'badge-info' },
  sent: { label: 'Sent', badge: 'badge-primary' },
  accepted: { label: 'Accepted', badge: 'badge-success' },
  declined: { label: 'Declined', badge: 'badge-danger' },
  expired: { label: 'Expired', badge: 'badge-gray' },
}

// ── Catalog Data (Products, Services, Recurring) ─────────────
interface CatalogProduct {
  id: string; sku: string; name: string; manufacturer: string
  unitCost: number; unitPrice: number; stockAvailable: number; leadTimeDays: number
}

interface CatalogService {
  id: string; sku: string; name: string; department: string
  rateType: string; unitCost: number; unitPrice: number
}

interface CatalogRecurring {
  id: string; sku: string; name: string; billingCycle: string
  monthlyCost: number; monthlyPrice: number
}

const productCatalog = reactive<CatalogProduct[]>([])
// Catalog prices before any price book override, so books can be switched.
const standardPrices = new Map<string, number>()
const serviceCatalog = reactive<CatalogService[]>([])
const recurringCatalog = reactive<CatalogRecurring[]>([])

// ── Row Interface ────────────────────────────────────────────
interface QuoteRow {
  supplierQuoteItemId?: string
  id: string
  rowType: RowType
  source: ItemSource
  productId?: string
  sku: string
  description: string
  manufacturer?: string
  stockAvailable?: number
  leadTimeDays?: number
  rateType?: string
  billingCycle?: string
  quantity: number
  multiplier: number
  unitCost: number
  unitPrice: number
  discountPercent: number
  lineTotal: number
  marginPercent: number
  isOptional: boolean
  isSelected: boolean
  isPrintable: boolean
  headingText?: string
  commentText?: string
  siteId?: string
  fulfilmentSource?: FulfilmentSource
}

// ── Quote State ──────────────────────────────────────────────
const quoteNumber = ref('Loading quote…')
const customerName = ref('')
const customerId = ref('')
const quoteStatus = ref<QuoteStatus>('draft')
const validUntil = ref('')
const currency = ref<Currency>('SAR')
const fxRate = ref(1)
const version = ref(1)
const isCurrent = ref(true)
const revisionReason = ref('')
const versions = ref<QuoteVersion[]>([])
const jobSites = ref<CustomerSite[]>([])
const showHistory = ref(false)
// Catalog prices are held in SAR; a USD quote divides by its pinned rate (SAR per USD).
function toQuoteCurrency(sar: number): number {
  return currency.value === 'SAR' || !fxRate.value ? sar : Math.round((sar / fxRate.value) * 100) / 100
}

// ── Price book ───────────────────────────────────────────────
const priceBookId = ref('')
const bookItems = ref(new Set<string>())
const currentBook = ref<PriceBook | null>(null)
// A list fixed for one project: its prices are not changed inside the quote.
// The API applies the same prices on save, so this only keeps the screen honest.
const fixedBook = computed(() => !!currentBook.value?.opportunityId)
const isFixed = (row: QuoteRow) => fixedBook.value && row.rowType === 'item' && !!row.productId && bookItems.value.has(`${row.source}:${row.productId}`)
const allowedItem = (kind: string, id: string) => inPriceBook(priceBookId.value, bookItems.value, kind, id)
const priceBooks = ref<PriceBook[]>([])
const today = new Date().toISOString().slice(0, 10)
// Books the API accepts for this quote: active, in date, general or this customer's.
const bookOptions = computed(() => priceBooks.value.filter(b =>
  b.id === priceBookId.value || (b.isActive && (!b.customerId || b.customerId === customerId.value)
    && (!b.opportunityId || b.opportunityId === loadedQuote.value?.projectId)
    && (!b.validFrom || b.validFrom.slice(0, 10) <= today) && (!b.validTo || b.validTo.slice(0, 10) >= today))))
const priceBookName = computed(() => priceBooks.value.find(b => b.id === priceBookId.value)?.name ?? '')

function catalogPrice(kind: string, id?: string): number | undefined {
  if (!id) return undefined
  if (kind === 'product') return productCatalog.find(p => p.id === id)?.unitPrice
  if (kind === 'service') return serviceCatalog.find(p => p.id === id)?.unitPrice
  if (kind === 'recurring') return recurringCatalog.find(p => p.id === id)?.monthlyPrice
  return undefined
}
async function applyBookPrices(id: string) {
  const book = id ? (await priceBooksService.get(id)).data : null
  currentBook.value = book
  bookItems.value = new Set((book?.entries ?? []).map(e => `${e.kind ?? 'product'}:${e.productId}`))
  for (const p of productCatalog) p.unitPrice = standardPrices.get(`product:${p.id}`) ?? p.unitPrice
  for (const p of serviceCatalog) p.unitPrice = standardPrices.get(`service:${p.id}`) ?? p.unitPrice
  for (const p of recurringCatalog) p.monthlyPrice = standardPrices.get(`recurring:${p.id}`) ?? p.monthlyPrice
  if (!book) return
  for (const entry of book.entries) {
    const kind = entry.kind ?? 'product'
    if (kind === 'product') { const p = productCatalog.find(x => x.id === entry.productId); if (p) p.unitPrice = entry.customPrice }
    if (kind === 'service') { const p = serviceCatalog.find(x => x.id === entry.productId); if (p) p.unitPrice = entry.customPrice }
    if (kind === 'recurring') { const p = recurringCatalog.find(x => x.id === entry.productId); if (p) p.monthlyPrice = entry.customPrice }
  }
}
function applyFixedPrices() {
  for (const row of rows.value) {
    const price = isFixed(row) ? catalogPrice(row.source, row.productId) : undefined
    if (price === undefined) continue
    row.unitPrice = toQuoteCurrency(price); row.discountPercent = 0
    recalcRow(row)
  }
}
async function changePriceBook(id: string) {
  if (locked.value) return
  try {
    await applyBookPrices(id)
    priceBookId.value = id
  } catch (e) { window.alert(errorMessage(e)); return }
  if (fixedBook.value) {
    applyFixedPrices()
    showSaveToast(`Fixed project prices from ${priceBookName.value} applied — save the draft to keep them`)
    return
  }
  // New lines use the book's prices; existing lines change only if asked.
  const changes = rows.value.flatMap(row => {
    if (row.rowType !== 'item' || !['product', 'service', 'recurring'].includes(row.source)) return []
    const price = catalogPrice(row.source, row.productId)
    if (price === undefined) return []
    const next = toQuoteCurrency(price)
    return next !== row.unitPrice ? [{ row, next }] : []
  })
  const label = id ? `"${priceBookName.value}"` : 'standard pricing'
  if (changes.length && window.confirm(`Update the price on ${changes.length} existing line${changes.length === 1 ? '' : 's'} to ${label}?`)) {
    for (const { row, next } of changes) { row.unitPrice = next; recalcRow(row) }
  }
  showSaveToast(`Price book set to ${id ? priceBookName.value : 'standard pricing'} — save the draft to keep it`)
}
const fulfilmentOptions: { value: FulfilmentSource; label: string }[] = [
  { value: 'stock', label: 'From stock' },
  { value: 'purchase', label: 'Purchase' },
  { value: 'service', label: 'Service' },
]
const notes = ref('')
const discountPercent = ref(0)
const paymentTerms = ref('Net 30')
const deliveryTerms = ref('Ex-Works')

// ── Builder Tabs ─────────────────────────────────────────────
type BuilderTab = 'items' | 'addresses' | 'notes' | 'documents'
const builderTab = ref<BuilderTab>('items')

// ── Sold To / Ship To ────────────────────────────────────────
const soldTo = ref({ contactName: '', company: '', address: '', city: '', country: 'Saudi Arabia', phone: '', email: '' })

const shipTo = ref({
  contactName: '',
  company: '',
  address: '',
  city: '',
  country: 'Saudi Arabia',
  phone: '',
  email: '',
})

function copySoldToShipTo() {
  shipTo.value = { ...soldTo.value }
}

// ── Notes Fields ─────────────────────────────────────────────
const introductionText = ref('We are pleased to submit the following quotation for your review and consideration.')
const closingText = ref('This quotation is valid for the period indicated above. We look forward to your favorable response.')
const internalNotes = ref('')
const purchasingNotes = ref('')
const statementOfWork = ref('')

// ── Spotlight Search ─────────────────────────────────────────
const spotlightQuery = ref('')
const spotlightActive = computed(() => spotlightQuery.value.trim().length > 0)

function isSpotlightMatch(row: QuoteRow): boolean {
  if (!spotlightActive.value) return true
  const q = spotlightQuery.value.toLowerCase().trim()
  return (
    row.description.toLowerCase().includes(q) ||
    row.sku.toLowerCase().includes(q) ||
    (row.manufacturer?.toLowerCase().includes(q) ?? false) ||
    (row.headingText?.toLowerCase().includes(q) ?? false) ||
    (row.commentText?.toLowerCase().includes(q) ?? false)
  )
}

// ── Procurement ──────────────────────────────────────────────
const procurementStore = useProcurementStore()

const outOfStockRows = computed(() =>
  itemRows.value.filter(r =>
    r.source === 'product' &&
    (r.stockAvailable == null || r.stockAvailable === 0 || (r.stockAvailable != null && r.stockAvailable < r.quantity)),
  ),
)

const stockSufficient = computed(() =>
  itemRows.value.filter(r =>
    r.source === 'product' && r.stockAvailable != null && r.stockAvailable >= r.quantity,
  ),
)

function stockStatus(row: QuoteRow): 'in-stock' | 'low-stock' | 'out-of-stock' | 'na' {
  if (row.source !== 'product') return 'na'
  if (row.stockAvailable == null) return 'out-of-stock'
  if (row.stockAvailable === 0) return 'out-of-stock'
  if (row.stockAvailable < row.quantity) return 'low-stock'
  return 'in-stock'
}

function stockLabel(row: QuoteRow): string {
  const status = stockStatus(row)
  if (status === 'in-stock') return `${row.stockAvailable} in stock`
  if (status === 'low-stock') return `${row.stockAvailable} avail (need ${row.quantity})`
  if (status === 'out-of-stock' && row.leadTimeDays) return `${row.leadTimeDays}d lead time`
  if (status === 'out-of-stock') return 'Out of stock'
  return ''
}

const showPOModal = ref(false)

async function generatePOFromQuote() {
  if (outOfStockRows.value.length === 0) return

  const supplierGroups: Record<string, typeof outOfStockRows.value> = {}
  for (const row of outOfStockRows.value) {
    const supplier = row.manufacturer || 'Unknown Supplier'
    if (!supplierGroups[supplier]) supplierGroups[supplier] = []
    supplierGroups[supplier].push(row)
  }

  try {
  for (const [supplier, items] of Object.entries(supplierGroups)) {
    const poItems = items.map(item => {
      const needQty = item.stockAvailable != null ? Math.max(0, item.quantity - item.stockAvailable) : item.quantity
      return {
        id: uid(),
        productId: item.productId,
        productSku: item.sku,
        productName: item.description,
        manufacturerName: item.manufacturer || '',
        quantity: needQty,
        unitCost: item.unitCost,
        total: needQty * item.unitCost,
        receivedQty: 0,
        leadTimeDays: item.leadTimeDays || 30,
      }
    })
    const subtotal = poItems.reduce((s, i) => s + i.total, 0)
    const shippingCost = 0
    const customsDuty = 0
    await procurementStore.addPurchaseOrder({
      id: uid(),
      poNumber: '',
      supplierName: supplier,
      status: 'draft',
      items: poItems,
      subtotal,
      shippingCost,
      customsDuty,
      total: subtotal + shippingCost + customsDuty,
      currency: currency.value,
      expectedDelivery: new Date(Date.now() + 30 * 86400000).toISOString().slice(0, 10),
      sourceQuoteId: String(route.params.id),
      sourceQuoteNumber: quoteNumber.value,
      notes: `Auto-generated from ${quoteNumber.value} for out-of-stock items.`,
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    })
  }
  showSaveToast(`${Object.keys(supplierGroups).length} PO(s) created for ${outOfStockRows.value.length} items`)
  showPOModal.value = false
  } catch (error) { window.alert(errorMessage(error)) }
}

// ── Accepted sale and supplier price history ──────────────────────────
const showPriceHistoryModal = ref(false)
const priceHistoryProductId = ref('')
const priceHistoryTargetRowId = ref<string | null>(null)
const priceHistoryProduct = computed(() => productCatalog.find(p => p.id === priceHistoryProductId.value))
function openPriceHistory(productId: string, targetRowId?: string) {
 priceHistoryProductId.value = productId
 priceHistoryTargetRowId.value = targetRowId ?? null
 showPriceHistoryModal.value = true
}
function applyPriceFromHistory(entry: SalePrice) {
 if (locked.value || !canPrice.value) return
 try {
  if (priceHistoryTargetRowId.value) {
   const row = rows.value.find(r => r.id === priceHistoryTargetRowId.value)
   if (!row) return
   if (isFixed(row)) throw new Error('This price is fixed by the project price list.')
   row.unitPrice = priceFromSale(entry.netUnitPrice, entry.fxRate, fxRate.value, row.discountPercent, discountPercent.value)
   recalcRow(row)
  } else {
   const product = priceHistoryProduct.value
   if (!product || !allowedItem('product', product.id)) throw new Error('Choose an item in the selected price book.')
   if (fixedBook.value) throw new Error('This price is fixed by the project price list.')
   const price = priceFromSale(entry.netUnitPrice, entry.fxRate, 1, 0, discountPercent.value)
   rows.value.push(makeProductRow(product.id, product.sku, product.name, product.manufacturer, product.stockAvailable, product.leadTimeDays, 1, product.unitCost, price))
  }
  showSaveToast(`Applied accepted sale price from ${entry.quoteNumber}. Unit cost unchanged.`)
  showPriceHistoryModal.value = false
 } catch(e) { window.alert(errorMessage(e)) }
}

function addSupplierPrice(item: SupplierLine, supplierCurrency: string) {
  if (locked.value || !item.productId || !allowedItem('product', item.productId)) { window.alert('Choose an item in the selected price book.'); return }
  const product = productCatalog.find(p => p.id === item.productId)
  if (!product) { window.alert('This product is unavailable in the active catalog.'); return }
  // The API resolves the supplier currency and pins the authoritative cost on save.
  const row = makeProductRow(product.id, product.sku, product.name, product.manufacturer, product.stockAvailable, item.leadTimeDays, item.quantity, supplierCurrency === 'SAR' ? item.unitCost : supplierCurrency === currency.value ? item.unitCost * fxRate.value : product.unitCost, product.unitPrice)
  row.supplierQuoteItemId = item.id
  rows.value.push(row)
  showSaveToast('Supplier item added. Save the draft to confirm its converted cost.')
}
// ── Rows ─────────────────────────────────────────────────────
const rows = ref<QuoteRow[]>([])

function makeProductRow(pid: string, sku: string, desc: string, mfr: string, stock: number, lead: number | undefined, qty: number, sarCost: number, sarPrice: number): QuoteRow {
  const cost = toQuoteCurrency(sarCost ?? 0); const price = toQuoteCurrency(sarPrice)
  const lt = qty * price
  return { id: uid(), rowType: 'item', source: 'product', productId: pid, sku, description: desc, manufacturer: mfr, stockAvailable: stock > 0 ? stock : undefined, leadTimeDays: lead, quantity: qty, multiplier: 1, unitCost: cost, unitPrice: price, discountPercent: 0, lineTotal: lt, marginPercent: price > 0 ? ((price - cost) / price) * 100 : 0, isOptional: false, isSelected: true, isPrintable: true }
}

function makeServiceRow(pid: string, sku: string, desc: string, rateType: string, qty: number, sarCost: number, sarPrice: number): QuoteRow {
  const cost = toQuoteCurrency(sarCost ?? 0); const price = toQuoteCurrency(sarPrice)
  const lt = qty * price
  return { id: uid(), rowType: 'item', source: 'service', productId: pid, sku, description: desc, rateType, quantity: qty, multiplier: 1, unitCost: cost, unitPrice: price, discountPercent: 0, lineTotal: lt, marginPercent: price > 0 ? ((price - cost) / price) * 100 : 0, isOptional: false, isSelected: true, isPrintable: true }
}

function makeRecurringRow(item: CatalogRecurring, qty: number): QuoteRow {
  const cost = toQuoteCurrency(item.monthlyCost ?? 0); const price = toQuoteCurrency(item.monthlyPrice)
  return { id: uid(), rowType: 'item', source: 'recurring', productId: item.id, sku: item.sku, description: item.name, billingCycle: item.billingCycle, quantity: qty, multiplier: 12, unitCost: cost, unitPrice: price, discountPercent: 0, lineTotal: qty * 12 * price, marginPercent: price > 0 ? ((price - cost) / price) * 100 : 0, isOptional: false, isSelected: true, isPrintable: true }
}
// A quote line for a catalog item at the current book's price, or null when it
// is no longer in the active catalog.
function catalogRow(kind: string, id: string, qty: number): QuoteRow | null {
  if (kind === 'product') {
    const p = productCatalog.find(x => x.id === id)
    return p ? makeProductRow(p.id, p.sku, p.name, p.manufacturer, p.stockAvailable, p.stockAvailable === 0 ? p.leadTimeDays : undefined, qty, p.unitCost, p.unitPrice) : null
  }
  if (kind === 'service') {
    const s = serviceCatalog.find(x => x.id === id)
    return s ? makeServiceRow(s.id, s.sku, s.name, s.rateType, qty, s.unitCost, s.unitPrice) : null
  }
  const r = recurringCatalog.find(x => x.id === id)
  return r ? makeRecurringRow(r, qty) : null
}

// ── Row Computations ─────────────────────────────────────────
function changeMargin(row: QuoteRow, event: Event) {
  try { row.unitPrice = priceForMargin(row.unitCost, Number((event.target as HTMLInputElement).value), row.discountPercent); recalcRow(row) }
  catch (e) { window.alert(errorMessage(e)); (event.target as HTMLInputElement).value = row.marginPercent.toFixed(1) }
}
function recalcRow(row: QuoteRow) {
  if (row.rowType !== 'item') return
  const gross = row.quantity * row.multiplier * row.unitPrice
  const disc = gross * (row.discountPercent / 100)
  row.lineTotal = Math.round((gross - disc) * 100) / 100
  const costTotal = row.quantity * row.multiplier * row.unitCost
  row.marginPercent = row.lineTotal > 0 ? ((row.lineTotal - costTotal) / row.lineTotal) * 100 : 0
}

// ── Item rows (for totals, exclude headings/comments/subtotals) ──
const itemRows = computed(() => rows.value.filter(r => r.rowType === 'item'))
const activeItemRows = computed(() => itemRows.value.filter(r => !r.isOptional || r.isSelected))

// ── Totals ───────────────────────────────────────────────────
const totals = computed(() => quoteTotals(activeItemRows.value.map(r => r.lineTotal), discountPercent.value || 0, vatPercent.value || 0))
const subtotal = computed(() => totals.value.subtotal)
const discountAmount = computed(() => totals.value.discount)
const subtotalAfterDiscount = computed(() => totals.value.net)
const vatPercent = ref(15)
const vatAmount = computed(() => totals.value.vat)
const total = computed(() => totals.value.total)
const totalCost = computed(() => activeItemRows.value.reduce((s, r) => s + r.quantity * r.multiplier * r.unitCost, 0))
const marginAmount = computed(() => subtotalAfterDiscount.value - totalCost.value)
const overallMargin = computed(() => subtotalAfterDiscount.value > 0 ? (marginAmount.value / subtotalAfterDiscount.value) * 100 : 0)

// Category breakdowns
const categoryBreakdown = computed(() => {
  const map: Record<ItemSource, { count: number; total: number }> = { product: { count: 0, total: 0 }, service: { count: 0, total: 0 }, recurring: { count: 0, total: 0 }, 'write-in': { count: 0, total: 0 } }
  for (const r of activeItemRows.value) {
    map[r.source].count++
    map[r.source].total += r.lineTotal
  }
  return map
})

// ── Approval Logic ───────────────────────────────────────────
const requiresApproval = computed(() => (canSeeMargins.value && overallMargin.value < 20) || discountPercent.value > 10 || total.value > 500000)
const approvalReasons = computed(() => {
  const reasons: string[] = []
  if (canSeeMargins.value && overallMargin.value < 20) reasons.push(`Low margin (${overallMargin.value.toFixed(1)}%)`)
  if (discountPercent.value > 10) reasons.push(`High discount (${discountPercent.value}%)`)
  if (total.value > 500000) reasons.push(`High value (${currency.value} ${formatSAR(total.value)})`)
  return reasons
})

// ── Filter Tabs ──────────────────────────────────────────────
type TabFilter = 'all' | ItemSource
const activeTab = ref<TabFilter>('all')

const filteredRows = computed(() => {
  if (activeTab.value === 'all') return rows.value
  return rows.value.filter(r => r.rowType !== 'item' || r.source === activeTab.value)
})

const tabCounts = computed(() => ({
  all: itemRows.value.length,
  product: itemRows.value.filter(r => r.source === 'product').length,
  service: itemRows.value.filter(r => r.source === 'service').length,
  recurring: itemRows.value.filter(r => r.source === 'recurring').length,
  'write-in': itemRows.value.filter(r => r.source === 'write-in').length,
}))

// ── Add Items: Search ────────────────────────────────────────
const addSource = ref<ItemSource | 'kit'>('product')
const searchQuery = ref('')
const catalogOpen = ref(true)


watch(searchQuery, () => { catalogOpen.value = true })

const catalogCounts = computed(() => ({ product: productCatalog.filter(p => allowedItem('product', p.id)).length, service: serviceCatalog.filter(p => allowedItem('service', p.id)).length, recurring: recurringCatalog.filter(p => allowedItem('recurring', p.id)).length }))

const searchResults = computed<{ id: string; sku: string; name: string; meta: string; price: string; stockLabel?: string; inStock?: boolean }[]>(() => {
  // An empty query browses the catalog; typing narrows it.
  const q = searchQuery.value.toLowerCase().trim()

  if (addSource.value === 'product') {
    return productCatalog.filter(p => allowedItem('product', p.id)).filter(p => !q || p.sku.toLowerCase().includes(q) || p.name.toLowerCase().includes(q) || p.manufacturer.toLowerCase().includes(q)).slice(0, 25).map(p => ({
      id: p.id, sku: p.sku, name: p.name, meta: p.manufacturer,
      price: `${currency.value} ${formatSAR(toQuoteCurrency(p.unitPrice))}`,
      stockLabel: p.stockAvailable > 0 ? `${p.stockAvailable} in stock` : `${p.leadTimeDays}d lead`,
      inStock: p.stockAvailable > 0,
    }))
  }
  if (addSource.value === 'service') {
    return serviceCatalog.filter(s => allowedItem('service', s.id)).filter(s => !q || s.sku.toLowerCase().includes(q) || s.name.toLowerCase().includes(q) || s.department.toLowerCase().includes(q)).slice(0, 25).map(s => ({
      id: s.id, sku: s.sku, name: s.name, meta: `${s.department} · ${s.rateType}`,
      price: `${currency.value} ${formatSAR(toQuoteCurrency(s.unitPrice))}/${s.rateType}`,
    }))
  }
  if (addSource.value === 'recurring') {
    return recurringCatalog.filter(r => allowedItem('recurring', r.id)).filter(r => !q || r.sku.toLowerCase().includes(q) || r.name.toLowerCase().includes(q)).slice(0, 25).map(r => ({
      id: r.id, sku: r.sku, name: r.name, meta: r.billingCycle,
      price: `${currency.value} ${formatSAR(toQuoteCurrency(r.monthlyPrice))}/mo`,
    }))
  }
  return []
})

// ── Add Items: Kits ──────────────────────────────────────────
const kits = computed(() => currentBook.value?.kits ?? [])
const kitCounts = ref<Record<string, number>>({})
watch(kits, list => { if (!list.length && addSource.value === 'kit') addSource.value = 'product' })
const kitResults = computed(() => {
  const q = searchQuery.value.toLowerCase().trim()
  return kits.value.map(kit => ({
    kit,
    price: toQuoteCurrency(kitPrice(kit, currentBook.value?.entries ?? [])),
    contents: kit.items.map(item => `${item.quantity} × ${currentBook.value?.entries.find(e => (e.kind ?? 'product') === item.kind && e.productId === item.itemId)?.productName ?? 'Unknown item'}`).join(', '),
  })).filter(entry => !q || entry.kit.name.toLowerCase().includes(q) || entry.contents.toLowerCase().includes(q))
})
// A kit becomes a heading and one line per item, each at the book's price, so
// stock, purchasing and margin work per item as for any other line.
function addKit(kit: PriceBookKit) {
  if (locked.value) return
  const count = kitCounts.value[kit.name] ?? 1
  try {
    const added = kitLines(kit, count).map(item => catalogRow(item.kind, item.itemId, item.quantity))
    if (added.some(row => !row)) throw new Error(`“${kit.name}” contains an item that is no longer in the active catalog. Update the kit in the price book first.`)
    addHeading(count === 1 ? kit.name : `${kit.name} × ${count}`)
    rows.value.push(...added as QuoteRow[])
    showSaveToast(`Added ${count} × ${kit.name}`)
    kitCounts.value[kit.name] = 1
  } catch (e) { window.alert(errorMessage(e)) }
}

function selectSearchItem(item: { id: string }) {
  if (locked.value || !allowedItem(addSource.value, item.id)) return
  const row = catalogRow(addSource.value, item.id, 1)
  if (!row) return
  rows.value.push(row)
  searchQuery.value = ''
}

// ── Quick Add Bar ────────────────────────────────────────────
const quickAddValue = ref('')
function handleQuickAdd() {
  const val = quickAddValue.value.trim()
  if (!val) return
  const parts = val.split(/[\s,]+/)
  const skuPart = (parts[0] ?? '').toUpperCase()
  const qty = parts.length > 1 ? parseInt(parts[1] ?? '1') || 1 : 1

  const catalogs = [['product', productCatalog], ['service', serviceCatalog], ['recurring', recurringCatalog]] as const
  for (const [kind, items] of catalogs) {
    const match = items.find(item => allowedItem(kind, item.id) && item.sku.toUpperCase() === skuPart)
    const row = match && catalogRow(kind, match.id, qty)
    if (!row) continue
    rows.value.push(row)
    quickAddValue.value = ''
    showSaveToast(`Added ${qty}× ${skuPart}`)
    return
  }
  showSaveToast(`SKU "${skuPart}" not found`)
}

// ── Add Special Rows ─────────────────────────────────────────
function addWriteInRow() {
  rows.value.push({ id: uid(), rowType: 'item', source: 'write-in', sku: '', description: '', quantity: 1, multiplier: 1, unitCost: 0, unitPrice: 0, discountPercent: 0, lineTotal: 0, marginPercent: 0, isOptional: false, isSelected: true, isPrintable: true })
}

function addHeading(text = 'Section Title') {
  rows.value.push({ id: uid(), rowType: 'heading', source: 'write-in', sku: '', description: '', headingText: text, quantity: 0, multiplier: 1, unitCost: 0, unitPrice: 0, discountPercent: 0, lineTotal: 0, marginPercent: 0, isOptional: false, isSelected: true, isPrintable: true })
}

function addComment() {
  rows.value.push({ id: uid(), rowType: 'comment', source: 'write-in', sku: '', description: '', commentText: '', quantity: 0, multiplier: 1, unitCost: 0, unitPrice: 0, discountPercent: 0, lineTotal: 0, marginPercent: 0, isOptional: false, isSelected: true, isPrintable: true })
}

function addSubtotalLine() {
  rows.value.push({ id: uid(), rowType: 'subtotal', source: 'write-in', sku: '', description: 'Subtotal', quantity: 0, multiplier: 1, unitCost: 0, unitPrice: 0, discountPercent: 0, lineTotal: 0, marginPercent: 0, isOptional: false, isSelected: true, isPrintable: true })
}

function removeRow(id: string) { rows.value = rows.value.filter(r => r.id !== id) }

function duplicateRow(row: QuoteRow) {
  const clone: QuoteRow = { ...row, id: uid() }
  const idx = rows.value.findIndex(r => r.id === row.id)
  rows.value.splice(idx + 1, 0, clone)
}

function toggleOptional(row: QuoteRow) {
  row.isOptional = !row.isOptional
  if (row.isOptional) row.isSelected = false
  else row.isSelected = true
}

function computeRunningSubtotal(upToIndex: number): number {
  let sum = 0
  for (let i = 0; i <= upToIndex; i++) {
    const r = rows.value[i]
    if (r?.rowType === 'item' && (!r.isOptional || r.isSelected)) sum += r.lineTotal
  }
  return sum
}

// ── Save Actions ─────────────────────────────────────────────
const saveMessage = ref('')
function showSaveToast(msg: string) { saveMessage.value = msg; window.setTimeout(() => { saveMessage.value = '' }, 2500) }
const saving = ref(false)
const exportingPdf = ref(false)
const appendixBusy = ref(false)
const appendices = ref<QuoteAppendix[]>([])
const pdfError = ref('')
const loadedQuote = ref<BuilderQuote | null>(null)
const locked = computed(() => !loadedQuote.value || !auth.can('quotes:update') || quoteStatus.value !== 'draft' || !isCurrent.value || saving.value || exportingPdf.value)
const canApprove = computed(() => auth.can('quotes:approve') && (!teamId.value || auth.user?.role === 'admin' || teams.value.find(t => t.id === teamId.value)?.leaderId === auth.user?.id))
function applyQuote(q: BuilderQuote) {
  loadedQuote.value = q
  teamId.value = q.teamId ?? ''
  appendices.value = q.appendices ?? []
  quoteNumber.value = q.quoteNumber; customerId.value = q.customerId; customerName.value = q.customerName
  quoteStatus.value = q.status; validUntil.value = q.validUntil?.slice(0, 10) ?? ''; currency.value = q.currency
  fxRate.value = q.fxRate ?? 1; version.value = q.version ?? 1; isCurrent.value = q.isCurrent !== false; revisionReason.value = q.revisionReason ?? ''
  notes.value = q.notes; discountPercent.value = q.discountPercent; vatPercent.value = q.vatPercent
  paymentTerms.value = q.paymentTerms || 'Net 30'; deliveryTerms.value = q.deliveryTerms || 'Ex-Works'
  introductionText.value = q.introductionText; closingText.value = q.closingText; internalNotes.value = q.internalNotes
  purchasingNotes.value = q.purchasingNotes; statementOfWork.value = q.statementOfWork
  soldTo.value = q.soldTo; shipTo.value = q.shipTo
  priceBookId.value = q.priceBookId ?? ''
  if (!soldTo.value.company) soldTo.value.company = q.customerName
  rows.value = q.lineItems.map(line => ({ ...line, unitCost: line.unitCost ?? 0, marginPercent: line.marginPercent ?? 0, sku: line.sku ?? '', productId: line.productId || line.serviceId || line.recurringServiceId, manufacturer: line.manufacturerName, siteId: line.siteId ?? '', fulfilmentSource: (line.fulfilmentSource ?? '') as FulfilmentSource }))
}
const catalogError = ref('')

async function loadVersions() {
  try { versions.value = (await quotesService.versions(String(route.params.id))).data } catch { versions.value = [] }
}
const jobLabel = ref('')
async function loadJobSites(q: BuilderQuote) {
  jobSites.value = []
  jobLabel.value = ''
  if (!q.opportunityId || !auth.can('opportunities:read')) return
  try {
    const job = (await opportunitiesService.get(q.opportunityId)).data
    jobSites.value = job.sites ?? []
    jobLabel.value = `${job.opportunityNumber} · ${job.title}`
  } catch { jobSites.value = [] }
}
async function loadQuote() {
  try {
    const quote = await quotesService.builder(String(route.params.id))
    applyQuote(quote.data)
    void loadVersions()
    void loadJobSites(quote.data)
    await applyBookPrices(priceBookId.value)
    if (!locked.value) applyFixedPrices()
  } catch (error) { window.alert(errorMessage(error)) }
}
onMounted(async () => {
  try {
    const catalog = await http.get<ApiResponse<{ products: CatalogProduct[]; services: CatalogService[]; recurring: CatalogRecurring[] }>>('/catalog')
    productCatalog.push(...catalog.data.data.products)
    serviceCatalog.push(...catalog.data.data.services)
    recurringCatalog.push(...catalog.data.data.recurring)
    for (const p of productCatalog) standardPrices.set(`product:${p.id}`, p.unitPrice)
    for (const p of serviceCatalog) standardPrices.set(`service:${p.id}`, p.unitPrice)
    for (const p of recurringCatalog) standardPrices.set(`recurring:${p.id}`, p.monthlyPrice)
    if (auth.can('price-books:read')) priceBooks.value = await allPages(priceBooksService.list)
  } catch (error) {
    catalogError.value = 'The product and service catalog could not be loaded: ' + errorMessage(error)
  }
  try { teams.value = (await http.get<ApiResponse<typeof teams.value>>('/quotes/team-options')).data.data } catch (error) { catalogError.value = 'Quotation teams could not be loaded: ' + errorMessage(error) }
  await loadQuote()
  // The quotations list opens a locked quote with the revision ready to start.
  if (route.query.revise) {
    void router.replace({ path: route.path })
    if (canRevise.value) openRevise()
  }
})
watch(() => route.params.id, (id, previous) => {
  if (id && previous && id !== previous && route.path.endsWith('/builder')) void loadQuote()
})
async function saveDraft(): Promise<boolean> {
  if (locked.value || appendixBusy.value || !loadedQuote.value) return false
  if (appendices.value.some(item => !item.label.trim())) { pdfError.value = 'Give every appendix a label before saving.'; return false }
  saving.value = true
  try {
    const payload: BuilderInput = {
      lockVersion: loadedQuote.value.lockVersion, customerId: customerId.value, opportunityId: loadedQuote.value.opportunityId || null,
      priceBookId: priceBookId.value || null, teamId: teamId.value || null,
      currency: currency.value, validUntil: validUntil.value || null, discountPercent: discountPercent.value, vatPercent: vatPercent.value,
      notes: notes.value, paymentTerms: paymentTerms.value, deliveryTerms: deliveryTerms.value,
      introductionText: introductionText.value, closingText: closingText.value, internalNotes: internalNotes.value,
      purchasingNotes: purchasingNotes.value, statementOfWork: statementOfWork.value, soldTo: soldTo.value, shipTo: shipTo.value,
      appendices: appendices.value.map(item => ({documentVersionId:item.documentVersionId,label:item.label.trim()})),
      rows: rows.value.map(row => ({
        supplierQuoteItemId: row.supplierQuoteItemId,
        id: row.id, rowType: row.rowType, source: row.source,
        productId: row.source === 'product' ? row.productId : undefined,
        serviceId: row.source === 'service' ? row.productId : undefined,
        recurringServiceId: row.source === 'recurring' ? row.productId : undefined,
        sku: row.sku, description: row.description, manufacturer: row.manufacturer,
        stockAvailable: row.stockAvailable, leadTimeDays: row.leadTimeDays,
        quantity: row.quantity, multiplier: row.multiplier, unitCost: row.unitCost, unitPrice: row.unitPrice,
        discountPercent: row.discountPercent, isOptional: row.isOptional, isSelected: row.isSelected, isPrintable: row.isPrintable,
        headingText: row.headingText, commentText: row.commentText, rateType: row.rateType, billingCycle: row.billingCycle,
        siteId: row.siteId || undefined, fulfilmentSource: row.fulfilmentSource || undefined,
      })),
    }
    const result = await quotesService.saveBuilder(String(route.params.id), payload)
    applyQuote(result.data); showSaveToast('Draft saved'); return true
  } catch (error) { window.alert(errorMessage(error)); return false }
  finally { saving.value = false }
}
async function submitForApproval() {
  if (!await saveDraft()) return
  await transition('submit')
}
async function transition(action: 'submit' | 'approve' | 'reject' | 'send' | 'accept' | 'decline') {
  if (saving.value) return
  saving.value = true
  try {
    await quotesService[action](String(route.params.id))
    applyQuote((await quotesService.builder(String(route.params.id))).data)
    showSaveToast('Quote status updated')
  } catch (error) { window.alert(errorMessage(error)) }
  finally { saving.value = false }
}
// A draft is edited directly and a pending version is returned to draft first.
// Revising an accepted version keeps it as the sale until the new one is accepted.
const canRevise = computed(() => ['approved', 'sent', 'accepted', 'declined', 'expired'].includes(quoteStatus.value) && isCurrent.value && auth.can('quotes:revise'))
const acceptedVersion = computed(() => loadedQuote.value?.acceptedVersion)
const acceptedVersionId = computed(() => versions.value.find(v => v.version === acceptedVersion.value)?.id)
const reviseOpen = ref(false)
const reviseReason = ref('')
const reviseError = ref('')
function openRevise() { reviseReason.value = ''; reviseError.value = ''; reviseOpen.value = true }
async function createRevision() {
  const reason = reviseReason.value.trim()
  if (!reason) { reviseError.value = 'Say why the quote is being revised.'; return }
  saving.value = true
  try {
    const revised = await quotesService.revise(String(route.params.id), reason)
    reviseOpen.value = false
    await router.replace(`/quotes/${revised.data.id}/builder`)
    applyQuote(revised.data)
    void loadVersions()
  } catch (error) { reviseError.value = errorMessage(error) }
  finally { saving.value = false }
}
async function switchCurrency(next: 'SAR' | 'USD') {
  if (next === currency.value || locked.value) return
  if (!window.confirm(`Convert every line to ${next} at the current rate? The rate is pinned to this version.`)) return
  if (!await saveDraft()) return
  saving.value = true
  try { applyQuote((await quotesService.changeCurrency(String(route.params.id), next)).data); showSaveToast(`Converted to ${next}`) }
  catch (error) { window.alert(errorMessage(error)) }
  finally { saving.value = false }
}
const currentVersionId = computed(() => versions.value.find(v => v.isCurrent)?.id)
function fmtDateTime(ts: string) { return new Date(ts).toLocaleString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' }) }
const contractOpen = ref(false)
const contractError = ref('')
const contractDates = ref({startDate:new Date().toISOString().slice(0,10),endDate:''})
async function convertToContract() {
  if (saving.value) return
  contractError.value = ''
  if (contractDates.value.endDate <= contractDates.value.startDate) { contractError.value = 'End date must be after the start date.'; return }
  saving.value = true
  try { await quotesService.convertToContract(String(route.params.id), { title: `${customerName.value} — ${quoteNumber.value}`, type: 'sales', ...contractDates.value, terms: paymentTerms.value }); contractOpen.value = false; await router.push('/contracts') }
  catch (error) { contractError.value = errorMessage(error) } finally { saving.value = false }
}

// ── Print ────────────────────────────────────────────────────
async function printQuote() {
  if (exportingPdf.value || saving.value || appendixBusy.value || !loadedQuote.value) return
  pdfError.value = ''
  // Export canonical saved data. Stop if saving failed or a concurrent edit won.
  if (quoteStatus.value === 'draft' && auth.can('quotes:update') && !await saveDraft()) return
  exportingPdf.value = true
  try {
    const blob = await quotesService.pdf(String(route.params.id),loadedQuote.value.lockVersion)
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a'); link.href = url; link.download = `${quoteNumber.value}.pdf`; link.click()
    window.setTimeout(() => URL.revokeObjectURL(url),60_000)
  } catch(error) {
    const data = (error as {response?:{data?:unknown}}).response?.data
    if (data instanceof Blob) {
      try { pdfError.value = JSON.parse(await data.text()).error?.message || 'PDF export failed.' } catch { pdfError.value = 'PDF export failed. Try again.' }
    } else { pdfError.value = errorMessage(error) }
  } finally { exportingPdf.value = false }
}

// ── Excel/CSV Export ─────────────────────────────────────────
function exportExcel() {
  const sep = ','
  const esc = (v: string) => `"${v.replace(/"/g, '""')}"`

  const headerRow = ['#', 'Type', 'SKU', 'Description', 'Manufacturer', 'Qty', 'Multiplier', `Unit Cost (${currency.value})`, `Unit Price (${currency.value})`, 'Discount %', `Line Total (${currency.value})`, 'Margin %', 'Optional', 'Stock Status'].join(sep)

  let lineNum = 0
  const dataRows = rows.value.map(r => {
    if (r.rowType === 'heading') return ['', 'HEADING', '', esc(r.headingText || ''), '', '', '', '', '', '', '', '', '', ''].join(sep)
    if (r.rowType === 'comment') return ['', 'COMMENT', '', esc(r.commentText || ''), '', '', '', '', '', '', '', '', '', ''].join(sep)
    if (r.rowType === 'subtotal') return ['', 'SUBTOTAL', '', '', '', '', '', '', '', '', formatSAR(computeRunningSubtotal(rows.value.indexOf(r))), '', '', ''].join(sep)
    lineNum++
    const status = stockStatus(r)
    const stockStr = status === 'in-stock' ? `In stock (${r.stockAvailable})` : status === 'low-stock' ? `Low (${r.stockAvailable}/${r.quantity})` : status === 'out-of-stock' ? (r.leadTimeDays ? `${r.leadTimeDays}d lead` : 'Out of stock') : ''
    return [
      lineNum,
      sourceLabels[r.source],
      esc(r.sku),
      esc(r.description),
      esc(r.manufacturer || ''),
      r.quantity,
      r.multiplier,
      r.unitCost.toFixed(2),
      r.unitPrice.toFixed(2),
      r.discountPercent.toFixed(1),
      r.lineTotal.toFixed(2),
      r.marginPercent.toFixed(1),
      r.isOptional ? 'Yes' : 'No',
      esc(stockStr),
    ].join(sep)
  })

  const summaryRows = [
    '',
    ['', '', '', '', '', '', '', '', '', 'Subtotal', subtotal.value.toFixed(2), '', '', ''].join(sep),
    discountPercent.value > 0 ? ['', '', '', '', '', '', '', '', '', `Discount (${discountPercent.value}%)`, (-discountAmount.value).toFixed(2), '', '', ''].join(sep) : null,
    ['', '', '', '', '', '', '', '', '', `VAT (${vatPercent.value}%)`, vatAmount.value.toFixed(2), '', '', ''].join(sep),
    ['', '', '', '', '', '', '', '', '', 'Grand Total', total.value.toFixed(2), '', '', ''].join(sep),
    '',
    ['', '', '', '', '', '', '', '', '', 'Total Cost', totalCost.value.toFixed(2), '', '', ''].join(sep),
    ['', '', '', '', '', '', '', '', '', 'Margin', marginAmount.value.toFixed(2), '', '', ''].join(sep),
    ['', '', '', '', '', '', '', '', '', 'Margin %', overallMargin.value.toFixed(1) + '%', '', '', ''].join(sep),
  ].filter(Boolean)

  const metaRows = [
    `Quote Number,${quoteNumber.value}`,
    `Customer,${esc(customerName.value)}`,
    `Status,${statusConfig[quoteStatus.value].label}`,
    `Valid Until,${validUntil.value}`,
    `Payment Terms,${esc(paymentTerms.value)}`,
    `Delivery Terms,${esc(deliveryTerms.value)}`,
    `Currency,${currency.value}`,
    '',
  ]

  const csv = [...metaRows, headerRow, ...dataRows, ...summaryRows].join('\n')
  const BOM = '\uFEFF'
  const blob = new Blob([BOM + csv], { type: 'text/csv;charset=utf-8;' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = `${quoteNumber.value}_${customerName.value.replace(/[^a-zA-Z0-9]/g, '_')}.csv`
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  URL.revokeObjectURL(url)
  showSaveToast('Excel file downloaded')
}
</script>

<template>
  <div class="builder-page">
    <AppDialog v-model:open="contractOpen" title="Create contract from accepted quote" :busy="saving"><p>The contract will use this accepted quote's saved amount and currency.</p><form id="convert-contract" @submit.prevent="convertToContract"><label class="form-label" for="contract-start">Start date</label><input id="contract-start" v-model="contractDates.startDate" class="input form-input" type="date" required /><label class="form-label" for="contract-end">End date</label><input id="contract-end" v-model="contractDates.endDate" class="input form-input" type="date" required :min="contractDates.startDate" /><p v-if="contractError" class="form-error" role="alert">{{ contractError }}</p></form><template #footer><button class="btn" :disabled="saving" @click="contractOpen = false">Cancel</button><button class="btn btn-primary" form="convert-contract" type="submit" :disabled="saving">Create contract</button></template></AppDialog>
    <AppDialog v-model:open="reviseOpen" title="Revise this quote" :busy="saving">
      <p>A new version {{ version + 1 }} is created with the same quote number. {{ quoteStatus === 'accepted' ? '' : 'This version is frozen and kept in the history.' }}</p>
      <p v-if="quoteStatus === 'accepted'">Version {{ version }} stays the accepted sale, unchanged, until the customer accepts version {{ version + 1 }}. Stock already held and orders already placed then move to the new version.</p>
      <form id="revise-form" @submit.prevent="createRevision">
        <label class="form-label" for="revise-reason">Reason for the revision</label>
        <textarea id="revise-reason" v-model="reviseReason" class="form-input" rows="3" required maxlength="500" placeholder="e.g. Customer asked for two more cameras at the Jeddah branch" />
        <p v-if="reviseError" class="form-error" role="alert">{{ reviseError }}</p>
      </form>
      <template #footer><button class="btn" :disabled="saving" @click="reviseOpen = false">Cancel</button><button class="btn btn-primary" form="revise-form" type="submit" :disabled="saving">Create version {{ version + 1 }}</button></template>
    </AppDialog>
    <!-- Save Toast -->
    <Transition name="toast">
      <div v-if="saveMessage" class="save-toast"><CheckCircle2 :size="16" />{{ saveMessage }}</div>
    </Transition>

    <!-- Header -->
    <div class="builder-header">
      <div class="builder-header-left">
        <button class="btn btn-ghost btn-icon" @click="router.push('/quotes')"><ArrowLeft :size="20" /></button>
        <div>
          <h1 class="builder-title">{{ quoteNumber }} <span class="version-tag">v{{ version }}</span></h1>
          <div class="builder-subtitle">
            <span :class="['badge badge-dot', statusConfig[quoteStatus].badge]">{{ statusConfig[quoteStatus].label }}</span>
            <span class="text-muted">{{ customerName }}</span>
          </div>
        </div>
      </div>
      <div class="builder-header-actions">
<button v-if="auth.can('quotes:export')" class="btn btn-secondary btn-sm" @click="printQuote" :disabled="exportingPdf || saving || appendixBusy || !loadedQuote"><Printer :size="14" /> {{ exportingPdf ? 'Preparing PDF…' : 'Export PDF' }}</button>
        <button v-if="quoteStatus === 'pending-approval' && canApprove" class="btn btn-sm" :disabled="saving" @click="transition('approve')">Approve</button>
        <button v-if="quoteStatus === 'pending-approval' && canApprove" class="btn btn-sm" :disabled="saving" @click="transition('reject')">Return to draft</button>
        <button v-if="quoteStatus === 'approved' && auth.can('quotes:send')" class="btn btn-sm" :disabled="saving" @click="transition('send')">Mark sent</button>
        <button v-if="quoteStatus === 'sent' && auth.can('quotes:accept')" class="btn btn-sm" :disabled="saving" @click="transition('accept')">Mark accepted</button>
        <button v-if="quoteStatus === 'sent' && auth.can('quotes:accept')" class="btn btn-sm" :disabled="saving" @click="transition('decline')">Mark declined</button>
        <button v-if="quoteStatus === 'accepted' && auth.can('contracts:create')" class="btn btn-sm" :disabled="saving" @click="contractError = ''; contractOpen = true">Create contract</button>
        <button v-if="canRevise" class="btn btn-sm" :disabled="saving" @click="openRevise">Revise</button>
        <button class="btn btn-secondary btn-sm" @click="saveDraft" :disabled="locked"><Save :size="14" /> Save Draft</button>
        <button v-if="auth.can('quotes:submit')" class="btn btn-primary btn-sm" @click="submitForApproval" :disabled="locked"><Send :size="14" /> Submit</button>
      </div>
    </div>

    <div v-if="loadedQuote && !isCurrent" class="version-banner" role="status">
      You are viewing version {{ version }}, which has been superseded. It is read-only.
      <button v-if="currentVersionId" class="btn btn-sm" @click="router.push(`/quotes/${currentVersionId}/builder`)">Open the current version</button>
    </div>
    <div v-else-if="quoteStatus === 'accepted' && canRevise" class="version-banner version-banner--info" role="status">
      This version is accepted, so it is read-only. To change it, start a new version; this one stays in the history.
      <button class="btn btn-sm" :disabled="saving" @click="openRevise">Revise quote</button>
    </div>
    <div v-else-if="acceptedVersion" class="version-banner version-banner--info" role="status">
      <span>Version {{ acceptedVersion }} is the accepted sale until this version is accepted.<template v-if="revisionReason"> Reason for version {{ version }}: {{ revisionReason }}</template></span>
      <button v-if="acceptedVersionId" class="btn btn-sm" @click="router.push(`/quotes/${acceptedVersionId}/builder`)">Open version {{ acceptedVersion }}</button>
    </div>
    <div v-else-if="revisionReason" class="version-banner version-banner--info" role="status">Version {{ version }} — {{ revisionReason }}</div>

    <!-- Info Bar -->
    <div v-show="panels.details" id="quote-details" class="info-bar">
      <label class="info-field">Quotation team<select v-model="teamId" :disabled="locked" class="info-select"><option v-if="!loadedQuote?.teamId || auth.user?.role === 'admin'" value="">Unassigned</option><option v-for="team in teams" :key="team.id" :value="team.id">{{ team.name }}</option></select></label>
      <div class="info-field">
        <label class="info-label">Customer</label>
        <span class="info-value"><Building2 :size="14" class="info-icon" /> {{ customerName }}</span>
      </div>
      <div v-if="loadedQuote?.opportunityId" class="info-field">
        <label class="info-label">Opportunity</label>
        <RouterLink :to="`/opportunities/${loadedQuote.opportunityId}`" class="info-value info-link">{{ jobLabel || 'Open opportunity' }}</RouterLink>
      </div>
      <div v-else-if="loadedQuote?.contractId" class="info-field">
        <label class="info-label">Raised under</label>
        <span class="info-value">Contract</span>
      </div>
      <div class="info-field">
        <label class="info-label">Currency</label>
        <select v-if="!locked && auth.can('quotes:update')" class="info-select" :value="currency" @change="switchCurrency(($event.target as HTMLSelectElement).value as 'SAR' | 'USD')">
          <option value="SAR">SAR</option><option value="USD">USD</option>
        </select>
        <span v-else class="info-value">{{ currency }}</span>
        <span v-if="currency !== 'SAR'" class="text-muted text-xs">1 {{ currency }} = {{ fxRate }} SAR (pinned)</span>
      </div>
      <div class="info-field">
        <label class="info-label" for="quote-price-book">Price book</label>
        <select v-if="!locked && canPrice" id="quote-price-book" class="info-select" :value="priceBookId" @change="changePriceBook(($event.target as HTMLSelectElement).value)">
          <option value="">Standard pricing</option>
          <option v-for="b in bookOptions" :key="b.id" :value="b.id">{{ b.name }}{{ b.opportunityId ? ' · project, fixed prices' : b.customerId ? ' · customer' : '' }}</option>
        </select>
        <span v-else class="info-value">{{ priceBookName || 'Standard pricing' }}</span>
        <span v-if="fixedBook" class="fixed-note"><Lock :size="11" /> Prices fixed for this project</span>
      </div>
      <div class="info-field">
        <label class="info-label">Valid Until</label>
        <input :disabled="locked" v-model="validUntil" type="date" class="info-date" />
      </div>
      <div class="info-field">
        <label class="info-label">Payment Terms</label>
        <select :disabled="locked" v-model="paymentTerms" class="info-select">
          <option>Net 30</option><option>Net 60</option><option>50% Advance, 50% on Delivery</option><option>100% Advance</option>
        </select>
      </div>
      <div class="info-field">
        <label class="info-label">Delivery</label>
        <select :disabled="locked" v-model="deliveryTerms" class="info-select">
          <option>Ex-Works</option><option>FOB</option><option>CIF</option><option>DDP</option>
        </select>
      </div>
    </div>

    <div v-if="versions.length > 1" class="card version-history">
      <button class="btn btn-ghost btn-sm" @click="showHistory = !showHistory">{{ showHistory ? 'Hide' : 'Show' }} version history ({{ versions.length }})</button>
      <table v-if="showHistory" class="table table-compact">
        <thead><tr><th>Version</th><th>Status</th><th class="text-right">Total</th><th>Reason</th><th>Created</th></tr></thead>
        <tbody>
          <tr v-for="v in versions" :key="v.id" :class="{ 'version-row--open': v.id === String(route.params.id) }">
            <td><a href="#" @click.prevent="router.push(`/quotes/${v.id}/builder`)">v{{ v.version }}</a><span v-if="v.isCurrent" class="badge badge-success">current</span></td>
            <td>{{ v.status }}</td>
            <td class="text-right text-mono">{{ v.currency }} {{ formatSAR(v.total) }}</td>
            <td>{{ v.revisionReason || '—' }}</td>
            <td>{{ fmtDateTime(v.createdAt) }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Builder Tabs -->
    <p v-if="pdfError" class="form-error" role="alert">{{ pdfError }}</p>
    <p v-if="exportingPdf" role="status">Preparing PDF and converting supporting documents…</p>
    <div class="builder-tabs">
      <button :class="['builder-tab', builderTab === 'items' && 'builder-tab--active']" @click="builderTab = 'items'">
        <Package :size="16" /> Document Items <span class="builder-tab-count">{{ itemRows.length }}</span>
      </button>
      <button :class="['builder-tab', builderTab === 'addresses' && 'builder-tab--active']" @click="builderTab = 'addresses'">
        <MapPin :size="16" /> Sold To / Ship To
      </button>
      <button :class="['builder-tab', builderTab === 'documents' && 'builder-tab--active']" @click="builderTab = 'documents'"><FileText :size="16" /> Documents <span class="builder-tab-count">{{ appendices.length }}</span></button>
      <button :class="['builder-tab', builderTab === 'notes' && 'builder-tab--active']" @click="builderTab = 'notes'">
        <FileText :size="16" /> Notes
      </button>
      <div class="panel-toggles">
        <button type="button" class="btn btn-ghost btn-sm" :aria-expanded="panels.details" aria-controls="quote-details" @click="panels.details = !panels.details">
          <component :is="panels.details ? ChevronsDownUp : ChevronsUpDown" :size="14" /> {{ panels.details ? 'Hide details' : 'Show details' }}
        </button>
        <button v-if="builderTab === 'items'" type="button" class="btn btn-ghost btn-sm" :aria-expanded="panels.summary" aria-controls="quote-summary" @click="panels.summary = !panels.summary">
          <component :is="panels.summary ? PanelRightClose : PanelRightOpen" :size="14" /> {{ panels.summary ? 'Hide summary' : 'Show summary' }}
        </button>
      </div>
    </div>

    <!-- Tab: Document Items -->
    <div v-show="builderTab === 'items'" class="builder-content" :class="{ 'builder-content--wide': !panels.summary }">
      <div class="builder-main">
        <!-- With the summary hidden the totals stay in one line above the items. -->
        <div v-if="!panels.summary" class="summary-strip">
          <span>Subtotal <strong class="text-mono">{{ currency }} {{ formatSAR(subtotal) }}</strong></span>
          <span v-if="discountPercent">Discount {{ discountPercent }}% <strong class="text-mono">- {{ currency }} {{ formatSAR(discountAmount) }}</strong></span>
          <span>VAT <strong class="text-mono">{{ currency }} {{ formatSAR(vatAmount) }}</strong></span>
          <span>Total <strong class="text-mono summary-strip-total">{{ currency }} {{ formatSAR(total) }}</strong></span>
          <span v-if="canSeeMargins">Margin <strong :class="marginClass(overallMargin)">{{ overallMargin.toFixed(1) }}%</strong></span>
          <span v-if="requiresApproval" class="badge badge-warning" :title="approvalReasons.join(', ')">Approval required</span>
        </div>
        <!-- Add Items Panel -->
        <div v-if="!locked" class="card add-panel">
          <div class="add-panel-body">
            <p v-if="catalogError" class="catalog-error" role="alert">{{ catalogError }}</p>
            <!-- Source Tabs + Search -->
            <div class="add-top-row">
              <div class="source-tabs">
                <button v-for="src in (['product', 'service', 'recurring'] as ItemSource[])" :key="src" :class="['source-tab', addSource === src && 'source-tab--active']" @click="addSource = src">
                  <component :is="sourceIcons[src]" :size="14" /> {{ sourceLabels[src] }}
                </button>
                <button v-if="kits.length" :class="['source-tab', addSource === 'kit' && 'source-tab--active']" @click="addSource = 'kit'"><Boxes :size="14" /> Kits</button>
              </div>
              <button type="button" class="catalog-count" :aria-expanded="catalogOpen" @click="catalogOpen = !catalogOpen">
                <component :is="catalogOpen ? ChevronDown : ChevronRight" :size="13" />
                {{ addSource === 'kit' ? `${kits.length} in this price book` : `${catalogCounts[addSource as 'product' | 'service' | 'recurring']} in catalog` }}
              </button>
              <div class="add-special-btns">
                <button v-if="!priceBookId && canPrice && canSeeMargins" :disabled="locked" class="btn btn-ghost btn-sm" @click="addWriteInRow" title="Write-in (external item)"><FileText :size="14" /> Write-in</button>
                <button :disabled="locked" class="btn btn-ghost btn-sm" @click="addHeading()" title="Section heading"><Hash :size="14" /> Heading</button>
                <button :disabled="locked" class="btn btn-ghost btn-sm" @click="addComment" title="Comment line"><MessageSquare :size="14" /> Comment</button>
                <button :disabled="locked" class="btn btn-ghost btn-sm" @click="addSubtotalLine" title="Subtotal line"><Minus :size="14" /> Subtotal</button>
              </div>
            </div>

            <div class="add-search-row">
              <!-- Main search -->
              <div class="add-search-wrapper">
                <div class="search-input">
                  <Search :size="16" class="search-icon" />
                  <input v-model="searchQuery" type="text" class="form-input" :placeholder="addSource === 'kit' ? 'Search kits by name or item...' : `Search ${sourceLabels[addSource].toLowerCase()}s by SKU or name...`" />
                </div>

                <div v-if="catalogOpen && addSource === 'kit'" class="catalog-list">
                  <div v-for="{ kit, price, contents } in kitResults" :key="kit.name" class="kit-item">
                    <div class="dd-main">
                      <span class="dd-name font-medium">{{ kit.name }}</span>
                      <span class="dd-meta">{{ contents }}</span>
                    </div>
                    <div class="dd-right">
                      <span class="dd-price">{{ currency }} {{ formatSAR(price) }} / kit</span>
                      <input :value="kitCounts[kit.name] ?? 1" type="number" min="1" step="1" class="form-input kit-count" :aria-label="`Number of ${kit.name} kits`" @input="kitCounts[kit.name] = Number(($event.target as HTMLInputElement).value)" />
                      <button type="button" class="btn btn-primary btn-sm" @click="addKit(kit)"><Plus :size="14" /> Add kit</button>
                    </div>
                  </div>
                  <div v-if="!kitResults.length" class="dd-empty-inner"><Search :size="16" /> No kits match "{{ searchQuery }}"</div>
                </div>

                <div v-else-if="catalogOpen && searchResults.length" class="catalog-list">
                  <div v-for="item in searchResults" :key="item.id" class="dd-item-wrap">
                    <button type="button" class="dd-item" @click="selectSearchItem(item)">
                      <div class="dd-main">
                        <span class="dd-sku">{{ item.sku }}</span>
                        <span class="dd-name">{{ item.name }}</span>
                        <span v-if="item.meta" class="dd-meta">{{ item.meta }}</span>
                      </div>
                      <div class="dd-right">
                        <span class="dd-price">{{ item.price }}</span>
                        <span v-if="item.stockLabel" :class="['dd-stock', item.inStock ? 'dd-stock--in' : 'dd-stock--out']">
                          <span class="dd-stock-dot" /> {{ item.stockLabel }}
                        </span>
                      </div>
                    </button>
                    <button v-if="addSource === 'product'" type="button" class="dd-history-btn" title="View item price history" @click="openPriceHistory(item.id)">
                      <History :size="13" />
                    </button>
                  </div>
                </div>

                <div v-else-if="catalogOpen" class="catalog-list dd-empty">
                  <div v-if="searchQuery.trim()" class="dd-empty-inner"><Search :size="16" /> No results for "{{ searchQuery }}"</div>
                  <div v-else class="dd-empty-inner"><Search :size="16" /> No {{ sourceLabels[addSource as ItemSource].toLowerCase() }}s in the catalog yet. Run the catalog seed or add them under {{ addSource === 'product' ? 'Products' : addSource === 'service' ? 'Services' : 'Recurring Services' }}.</div>
                </div>
              </div>

              <!-- Quick Add -->
              <div class="quick-add">
                <Zap :size="14" class="quick-icon" />
                <input :disabled="locked" v-model="quickAddValue" type="text" class="form-input quick-input" placeholder="SKU, qty  (e.g. HIK-DS2CD2143, 10)" @keydown.enter="handleQuickAdd" />
              </div>
            </div>
          </div>
        </div>

        <!-- Row Type Tabs -->
        <div class="tabs">
          <button :class="['tab', activeTab === 'all' && 'tab--active']" @click="activeTab = 'all'">All <span class="tab-count">{{ tabCounts.all }}</span></button>
          <button v-for="src in (['product', 'service', 'recurring', 'write-in'] as ItemSource[])" :key="src" :class="['tab', activeTab === src && 'tab--active']" @click="activeTab = src">
            <component :is="sourceIcons[src]" :size="14" /> {{ sourceLabels[src] }} <span class="tab-count">{{ tabCounts[src] }}</span>
          </button>
        </div>

        <!-- Spotlight Search -->
        <div class="spotlight-bar">
          <Search :size="14" class="spotlight-icon" />
          <input v-model="spotlightQuery" type="text" class="spotlight-input" placeholder="Spotlight: type to highlight matching items..." />
          <span v-if="spotlightActive" class="spotlight-count">
            {{ filteredRows.filter(r => isSpotlightMatch(r)).length }} / {{ filteredRows.length }} matching
          </span>
          <button v-if="spotlightActive" class="btn btn-ghost btn-icon btn-sm" @click="spotlightQuery = ''"><X :size="14" /></button>
        </div>

        <details class="column-settings"><summary>Customize columns</summary><label v-for="(label, key) in { cost: 'Unit cost', margin: 'Margin', discount: 'Discount', multiplier: 'Multiplier' }" :key="key"><input v-model="visibleColumns[key]" type="checkbox" :disabled="(key === 'cost' || key === 'margin') && !canSeeMargins" /> {{ label }}</label></details>
        <!-- Line Items Table -->
        <div v-if="filteredRows.length" class="card">
          <div class="table-wrap" tabindex="0" aria-label="Quotation items, scroll horizontally for more columns">
            <table class="builder-table" :class="{ 'hide-cost': !visibleColumns.cost || !canSeeMargins, 'hide-margin': !visibleColumns.margin || !canSeeMargins, 'hide-discount': !visibleColumns.discount, 'hide-multiplier': !visibleColumns.multiplier }">
              <thead>
                <tr>
                  <th class="col-grip"></th>
                  <th class="col-num">#</th>
                  <th class="col-type">Type</th>
                  <th>Description / SKU</th>
                  <th class="text-center col-qty">Qty</th>
                  <th class="text-center col-mult">×</th>
                  <th class="text-right col-price col-cost">Unit Cost</th>
                  <th class="text-right col-price">Unit Price</th>
                  <th class="text-right col-disc">Disc%</th>
                  <th class="text-right col-total">Total</th>
                  <th class="text-right col-margin">Margin</th>
                  <th class="col-opt">Opt</th>
                  <th class="col-actions"></th>
                </tr>
              </thead>
              <tbody>
                <template v-for="(row, idx) in filteredRows" :key="row.id">
                  <!-- HEADING ROW -->
                  <tr v-if="row.rowType === 'heading'" class="heading-row" :class="{ 'item-row--spotlight-dim': spotlightActive && !isSpotlightMatch(row) }">
                    <td class="col-grip"><GripVertical :size="14" class="drag-handle" /></td>
                    <td></td>
                    <td :colspan="9 - Number(!visibleColumns.cost || !canSeeMargins) - Number(!visibleColumns.margin || !canSeeMargins) - Number(!visibleColumns.discount) - Number(!visibleColumns.multiplier)">
                      <input :disabled="locked" v-model="row.headingText" type="text" class="heading-input" placeholder="Section Title..." />
                    </td>
                    <td></td>
                    <td><button :disabled="locked" class="btn btn-ghost btn-icon btn-sm" @click="removeRow(row.id)"><Trash2 :size="14" /></button></td>
                  </tr>

                  <!-- COMMENT ROW -->
                  <tr v-else-if="row.rowType === 'comment'" class="comment-row" :class="{ 'item-row--spotlight-dim': spotlightActive && !isSpotlightMatch(row) }">
                    <td class="col-grip"><GripVertical :size="14" class="drag-handle" /></td>
                    <td></td>
                    <td :colspan="9 - Number(!visibleColumns.cost || !canSeeMargins) - Number(!visibleColumns.margin || !canSeeMargins) - Number(!visibleColumns.discount) - Number(!visibleColumns.multiplier)">
                      <input :disabled="locked" v-model="row.commentText" type="text" class="comment-input" placeholder="Add a comment or note..." />
                    </td>
                    <td></td>
                    <td><button :disabled="locked" class="btn btn-ghost btn-icon btn-sm" @click="removeRow(row.id)"><Trash2 :size="14" /></button></td>
                  </tr>

                  <!-- SUBTOTAL ROW -->
                  <tr v-else-if="row.rowType === 'subtotal'" class="subtotal-row" :class="{ 'item-row--spotlight-dim': spotlightActive }">
                    <td class="col-grip"><GripVertical :size="14" class="drag-handle" /></td>
                    <td></td>
                    <td :colspan="7 - Number(!visibleColumns.cost || !canSeeMargins) - Number(!visibleColumns.discount) - Number(!visibleColumns.multiplier)" class="subtotal-label">
                      <Minus :size="14" /> Running Subtotal
                    </td>
                    <td class="text-right subtotal-value">{{ currency }} {{ formatSAR(computeRunningSubtotal(rows.indexOf(row))) }}</td>
                    <td class="col-margin"></td>
                    <td></td>
                    <td><button :disabled="locked" class="btn btn-ghost btn-icon btn-sm" @click="removeRow(row.id)"><Trash2 :size="14" /></button></td>
                  </tr>

                  <!-- ITEM ROW -->
                  <tr v-else class="item-row" :class="{ 'item-row--optional': row.isOptional && !row.isSelected, 'item-row--selected-optional': row.isOptional && row.isSelected, 'item-row--spotlight-dim': spotlightActive && !isSpotlightMatch(row), 'item-row--spotlight-match': spotlightActive && isSpotlightMatch(row) }">
                    <td class="col-grip"><GripVertical :size="14" class="drag-handle" /></td>
                    <td class="col-num text-muted">{{ idx + 1 }}</td>
                    <td class="col-type">
                      <component :is="sourceIcons[row.source]" :size="14" :class="'source-icon source-icon--' + row.source" :title="sourceLabels[row.source]" />
                    </td>
                    <td>
                      <div class="desc-cell">
                        <input :disabled="locked" v-model="row.description" type="text" class="inline-input inline-input--desc" :title="row.description" :aria-label="`Description for ${row.sku || 'write-in item'}`" :placeholder="row.source === 'write-in' ? 'Enter item description...' : 'Description'" />
                        <div class="desc-meta">
                          <span v-if="row.sku" class="cell-sku">{{ row.sku }}</span>
                          <span v-if="row.source === 'write-in'" class="cell-writein">Write-in</span>
                          <span v-if="row.manufacturer" class="cell-mfr">{{ row.manufacturer }}</span>
                          <select v-if="jobSites.length" :disabled="locked" v-model="row.siteId" class="inline-select" title="Site">
                            <option value="">No site</option>
                            <option v-for="site in jobSites" :key="site.id" :value="site.id">{{ site.name }}</option>
                          </select>
                          <select :disabled="locked" v-model="row.fulfilmentSource" class="inline-select" title="How this line is fulfilled">
                            <option value="">Fulfilment…</option>
                            <option v-for="o in fulfilmentOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
                          </select>
                          <span v-if="row.rateType" class="cell-rate">{{ row.rateType }}</span>
                          <span v-if="row.billingCycle" class="cell-rate">{{ row.billingCycle }} × {{ row.multiplier }}mo</span>
                          <span v-if="stockStatus(row) === 'in-stock'" class="stock-badge stock-badge--in">
                            <PackageCheck :size="10" /> {{ row.stockAvailable }} in stock
                          </span>
                          <span v-else-if="stockStatus(row) === 'low-stock'" class="stock-badge stock-badge--low">
                            <AlertTriangle :size="10" /> {{ row.stockAvailable }}/{{ row.quantity }} avail
                          </span>
                          <span v-else-if="stockStatus(row) === 'out-of-stock'" class="stock-badge stock-badge--out">
                            <Truck :size="10" /> {{ row.leadTimeDays ? `${row.leadTimeDays}d lead` : 'Out of stock' }}
                          </span>
                        </div>
                      </div>
                    </td>
                    <td class="text-center col-qty">
                      <input :disabled="locked" v-model.number="row.quantity" type="number" min="1" class="inline-input inline-input--num" @change="recalcRow(row)" />
                    </td>
                    <td class="text-center col-mult">
                      <input :disabled="locked" v-model.number="row.multiplier" type="number" min="1" class="inline-input inline-input--num" @change="recalcRow(row)" />
                    </td>
                    <td class="text-right col-price col-cost">
                      <input v-if="canSeeMargins && row.source === 'write-in' && !loadedQuote?.lineItems.some(line => line.id === row.id)" v-model.number="row.unitCost" :disabled="locked" class="inline-input inline-input--price" type="number" min="0" step="0.01" aria-label="Initial unit cost" @change="recalcRow(row)" /><span v-else-if="canSeeMargins" title="Unit cost is fixed for this line">{{ formatSAR(row.unitCost) }}</span><span v-else>Restricted</span>
                    </td>
                    <td class="text-right col-price">
                      <input :disabled="locked || !canPrice || isFixed(row)" v-model.number="row.unitPrice" type="number" step="0.01" min="0" class="inline-input inline-input--price" :title="isFixed(row) ? 'Fixed by the project price list' : undefined" :aria-label="`Unit price for ${row.description}`" @change="recalcRow(row)" />
                      <span v-if="isFixed(row)" class="fixed-note"><Lock :size="10" /> Fixed</span>
                    </td>
                    <td class="text-right col-disc">
                      <div class="disc-wrap">
                        <input :disabled="locked || !canPrice || isFixed(row)" v-model.number="row.discountPercent" type="number" step="0.5" min="0" max="100" class="inline-input inline-input--disc" @change="recalcRow(row)" />
                        <span class="disc-sym">%</span>
                      </div>
                    </td>
                    <td class="text-right col-total whitespace-nowrap font-medium">{{ currency }} {{ formatSAR(row.lineTotal) }}</td>
                    <td class="text-right col-margin">
                      <input v-if="canSeeMargins" :disabled="locked || !canPrice || isFixed(row)" :value="row.marginPercent.toFixed(1)" type="number" step="0.1" max="99.99" class="inline-input inline-input--price" :aria-label="`Margin percentage for ${row.description}`" @change="changeMargin(row, $event)" /><span v-else>Restricted</span>
                    </td>
                    <td class="col-opt">
                      <button :disabled="locked" class="opt-btn" :class="{ 'opt-btn--active': row.isOptional }" :title="row.isOptional ? 'Mark as required' : 'Mark as optional'" @click="toggleOptional(row)">
                        <EyeOff v-if="row.isOptional && !row.isSelected" :size="14" />
                        <Eye v-else :size="14" />
                      </button>
                    </td>
                    <td class="col-actions">
                      <div class="row-actions">
                        <button v-if="row.source === 'product' && row.productId" class="btn btn-ghost btn-icon btn-sm price-history-btn" title="Item price history" @click="openPriceHistory(row.productId!, row.id)">
                          <History :size="13" />
                        </button>
                        <button :disabled="locked" class="btn btn-ghost btn-icon btn-sm" title="Duplicate" @click="duplicateRow(row)"><Copy :size="13" /></button>
                        <button :disabled="locked" class="btn btn-ghost btn-icon btn-sm" title="Remove" @click="removeRow(row.id)"><Trash2 :size="14" /></button>
                      </div>
                    </td>
                  </tr>
                </template>
              </tbody>
            </table>
          </div>
        </div>

        <div v-else class="empty-state">
          <Package :size="40" class="empty-state-icon" />
          <h3 class="empty-state-title">No line items</h3>
          <p class="empty-state-text">Search for products, services, or recurring items, use quick-add, or add a write-in item.</p>
        </div>
      </div>

      <!-- Summary Panel -->
      <div v-if="panels.summary" id="quote-summary" class="builder-summary">
        <div class="card summary-card">
          <div class="card-body">
            <h3 class="summary-title">Quote Summary</h3>

            <!-- Category Breakdown -->
            <div class="breakdown">
              <div v-for="src in (['product', 'service', 'recurring', 'write-in'] as ItemSource[])" :key="src" class="breakdown-row">
                <div class="breakdown-label">
                  <component :is="sourceIcons[src]" :size="13" :class="'source-icon--' + src" />
                  {{ sourceLabels[src] }} ({{ categoryBreakdown[src].count }})
                </div>
                <span class="text-mono">{{ currency }} {{ formatSAR(categoryBreakdown[src].total) }}</span>
              </div>
            </div>

            <div class="summary-divider" />

            <!-- Totals -->
            <div class="summary-rows">
              <div class="summary-row">
                <span>Subtotal</span>
                <span class="text-mono">{{ currency }} {{ formatSAR(subtotal) }}</span>
              </div>
              <div class="summary-row summary-row--input">
                <div class="disc-label">
                  <span>Discount</span>
                  <div class="disc-input-wrap">
                    <input :disabled="locked || !canPrice" v-model.number="discountPercent" type="number" step="0.5" min="0" max="100" class="disc-input" />
                    <span class="disc-input-sym">%</span>
                  </div>
                </div>
                <span class="text-mono text-danger">- {{ currency }} {{ formatSAR(discountAmount) }}</span>
              </div>
              <div class="summary-row summary-row--sub">
                <span class="font-medium">After Discount</span>
                <span class="text-mono font-medium">{{ currency }} {{ formatSAR(subtotalAfterDiscount) }}</span>
              </div>
              <div class="summary-row">
                <span>VAT ({{ vatPercent }}%)</span>
                <span class="text-mono">{{ currency }} {{ formatSAR(vatAmount) }}</span>
              </div>
              <div class="summary-row summary-row--total">
                <span class="font-bold">Total</span>
                <span class="summary-grand">{{ currency }} {{ formatSAR(total) }}</span>
              </div>
            </div>

            <!-- Cost Breakdown -->
            <div v-if="canSeeMargins" class="cost-section">
              <h4 class="cost-title">Cost & Margin</h4>
              <div class="summary-rows">
                <div class="summary-row"><span>Total Cost</span><span class="text-mono">{{ currency }} {{ formatSAR(totalCost) }}</span></div>
                <div class="summary-row"><span>Margin</span><span class="text-mono text-success">{{ currency }} {{ formatSAR(marginAmount) }}</span></div>
                <div class="summary-row"><span class="font-medium">Margin %</span><span :class="['font-bold', marginClass(overallMargin)]">{{ overallMargin.toFixed(1) }}%</span></div>
              </div>
              <div class="margin-bar-track"><div class="margin-bar-fill" :class="marginClass(overallMargin)" :style="{ width: `${Math.min(overallMargin, 50) * 2}%` }" /></div>
            </div>

            <!-- Procurement Needed -->
            <div v-if="outOfStockRows.length > 0 && auth.can('procurement:create')" class="procurement-section">
              <h4 class="procurement-title">
                <ShoppingCart :size="14" />
                Procurement Needed
              </h4>
              <div class="procurement-items">
                <div v-for="row in outOfStockRows" :key="row.id" class="procurement-item">
                  <div class="procurement-item-info">
                    <span class="procurement-item-name">{{ row.description }}</span>
                    <span class="procurement-item-meta">
                      {{ row.sku }} &middot;
                      <span v-if="row.stockAvailable != null && row.stockAvailable > 0">
                        Need {{ row.quantity - row.stockAvailable }} more
                      </span>
                      <span v-else>
                        {{ row.quantity }} units
                      </span>
                    </span>
                  </div>
                  <span :class="['stock-badge', stockStatus(row) === 'low-stock' ? 'stock-badge--low' : 'stock-badge--out']">
                    {{ row.leadTimeDays ? `${row.leadTimeDays}d` : 'N/A' }}
                  </span>
                </div>
              </div>
              <button class="btn btn-warning btn-sm procurement-btn" @click="showPOModal = true">
                <ShoppingCart :size="14" /> Generate PO ({{ outOfStockRows.length }} items)
              </button>
            </div>

            <div v-else-if="outOfStockRows.length === 0 && itemRows.some(r => r.source === 'product')" class="stock-ok">
              <PackageCheck :size="14" />
              <span>All product items are in stock</span>
            </div>

            <!-- Approval Warning -->
            <div v-if="requiresApproval" class="approval-warn">
              <AlertCircle :size="16" />
              <div>
                <strong>Approval Required</strong>
                <p v-for="reason in approvalReasons" :key="reason" class="approval-reason">{{ reason }}</p>
              </div>
            </div>

            <!-- Actions -->
            <div class="summary-actions">
              <button class="btn btn-primary btn-lg summary-action-btn" @click="saveDraft" :disabled="locked"><Save :size="16" /> Save Draft</button>
              <button v-if="auth.can('quotes:submit')" class="btn btn-success summary-action-btn" @click="submitForApproval" :disabled="locked"><CheckCircle2 :size="16" /> Submit for Approval</button>
              <div class="summary-secondary">

                <button v-if="auth.can('quotes:export') && canSeeMargins" class="btn btn-secondary btn-sm" @click="exportExcel"><FileSpreadsheet :size="14" /> Excel</button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Tab: Sold To / Ship To -->
    <div v-show="builderTab === 'documents'" class="tab-content-panel">
      <QuoteSupplierQuotes v-if="loadedQuote && canSeeMargins" :quote-id="loadedQuote.id" :currency="currency" :disabled="locked" @use-price="addSupplierPrice" />
      <QuoteAppendices v-if="loadedQuote" v-model="appendices" :customer-id="customerId" :disabled="locked || exportingPdf || !auth.can('quotes:documents')" @busy="appendixBusy = $event" />
      <!-- Supplier paperwork behind this quote: kept with the record, not printed into the PDF. -->
      <RecordAttachments v-if="loadedQuote" :disabled="locked || !auth.can('quotes:documents')" class="quote-attachments" entity-type="quote" :entity-id="loadedQuote.id" :entity-label="quoteNumber" />
    </div>

    <div v-show="builderTab === 'addresses'" class="tab-content-panel">
      <div class="addresses-grid">
        <div class="card address-card">
          <div class="address-card-header">
            <h3 class="address-card-title"><Building2 :size="16" /> Sold To</h3>
          </div>
          <div class="address-card-body">
            <div class="form-row">
              <div class="form-group">
                <label class="form-label">Contact Name</label>
                <input :disabled="locked" v-model="soldTo.contactName" type="text" class="form-input" />
              </div>
              <div class="form-group">
                <label class="form-label">Company</label>
                <input :disabled="locked" v-model="soldTo.company" type="text" class="form-input" />
              </div>
            </div>
            <div class="form-group">
              <label class="form-label">Address</label>
              <input :disabled="locked" v-model="soldTo.address" type="text" class="form-input" />
            </div>
            <div class="form-row">
              <div class="form-group">
                <label class="form-label">City</label>
                <input :disabled="locked" v-model="soldTo.city" type="text" class="form-input" />
              </div>
              <div class="form-group">
                <label class="form-label">Country</label>
                <input :disabled="locked" v-model="soldTo.country" type="text" class="form-input" />
              </div>
            </div>
            <div class="form-row">
              <div class="form-group">
                <label class="form-label">Phone</label>
                <input :disabled="locked" v-model="soldTo.phone" type="text" class="form-input" />
              </div>
              <div class="form-group">
                <label class="form-label">Email</label>
                <input :disabled="locked" v-model="soldTo.email" type="email" class="form-input" />
              </div>
            </div>
          </div>
        </div>

        <div class="card address-card">
          <div class="address-card-header">
            <h3 class="address-card-title"><MapPin :size="16" /> Ship To</h3>
            <button :disabled="locked" class="btn btn-ghost btn-sm" @click="copySoldToShipTo"><Copy :size="14" /> Copy from Sold To</button>
          </div>
          <div class="address-card-body">
            <div class="form-row">
              <div class="form-group">
                <label class="form-label">Contact Name</label>
                <input :disabled="locked" v-model="shipTo.contactName" type="text" class="form-input" />
              </div>
              <div class="form-group">
                <label class="form-label">Company</label>
                <input :disabled="locked" v-model="shipTo.company" type="text" class="form-input" />
              </div>
            </div>
            <div class="form-group">
              <label class="form-label">Address</label>
              <input :disabled="locked" v-model="shipTo.address" type="text" class="form-input" />
            </div>
            <div class="form-row">
              <div class="form-group">
                <label class="form-label">City</label>
                <input :disabled="locked" v-model="shipTo.city" type="text" class="form-input" />
              </div>
              <div class="form-group">
                <label class="form-label">Country</label>
                <input :disabled="locked" v-model="shipTo.country" type="text" class="form-input" />
              </div>
            </div>
            <div class="form-row">
              <div class="form-group">
                <label class="form-label">Phone</label>
                <input :disabled="locked" v-model="shipTo.phone" type="text" class="form-input" />
              </div>
              <div class="form-group">
                <label class="form-label">Email</label>
                <input :disabled="locked" v-model="shipTo.email" type="email" class="form-input" />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Tab: Notes -->
    <div v-show="builderTab === 'notes'" class="tab-content-panel">
      <div class="notes-grid">
        <div class="card notes-card notes-card--full">
          <div class="notes-card-header">
            <h3 class="notes-card-title">Introduction</h3>
            <span class="notes-hint">Printed before the quote body</span>
          </div>
          <div class="notes-card-body">
            <textarea :disabled="locked" v-model="introductionText" class="form-input notes-textarea" rows="4" placeholder="Opening text for your quotation..." />
          </div>
        </div>

        <div class="card notes-card notes-card--full">
          <div class="notes-card-header">
            <h3 class="notes-card-title">Statement of Work</h3>
            <span class="notes-hint">Detailed scope description</span>
          </div>
          <div class="notes-card-body">
            <textarea :disabled="locked" v-model="statementOfWork" class="form-input notes-textarea notes-textarea--lg" rows="8" placeholder="Describe the scope of work, deliverables, timeline, and acceptance criteria..." />
          </div>
        </div>

        <div class="card notes-card">
          <div class="notes-card-header">
            <h3 class="notes-card-title">Closing</h3>
            <span class="notes-hint">Printed after the quote body</span>
          </div>
          <div class="notes-card-body">
            <textarea :disabled="locked" v-model="closingText" class="form-input notes-textarea" rows="4" placeholder="Closing remarks, terms, or next steps..." />
          </div>
        </div>

        <div class="card notes-card">
          <div class="notes-card-header">
            <h3 class="notes-card-title">Internal Notes</h3>
            <span class="notes-hint notes-hint--private">Private — not printed</span>
          </div>
          <div class="notes-card-body">
            <textarea :disabled="locked" v-model="internalNotes" class="form-input notes-textarea" rows="4" placeholder="Internal notes for your team..." />
          </div>
        </div>

        <div class="card notes-card notes-card--full">
          <div class="notes-card-header">
            <h3 class="notes-card-title">Purchasing Notes</h3>
            <span class="notes-hint">Used in PO workflow</span>
          </div>
          <div class="notes-card-body">
            <textarea :disabled="locked" v-model="purchasingNotes" class="form-input notes-textarea" rows="3" placeholder="Notes for procurement team..." />
          </div>
        </div>
      </div>
    </div>

    <!-- Generate PO Modal -->
    <Teleport to="body">
      <div v-if="showPOModal" class="modal-backdrop" @click.self="showPOModal = false">
        <div class="modal modal-lg">
          <div class="modal-header">
            <h2 class="modal-title"><ShoppingCart :size="20" /> Generate Purchase Orders</h2>
            <button class="modal-close" @click="showPOModal = false"><X :size="20" /></button>
          </div>
          <div class="modal-body">
            <p class="po-modal-desc">
              The following <strong>{{ outOfStockRows.length }}</strong> items are out of stock or have insufficient quantity.
              Purchase orders will be grouped by manufacturer/supplier.
            </p>

            <div class="po-items-table">
              <table class="table">
                <thead>
                  <tr>
                    <th>Item</th>
                    <th>Manufacturer</th>
                    <th class="text-center">Needed</th>
                    <th class="text-center">In Stock</th>
                    <th class="text-center">To Order</th>
                    <th class="text-right">Est. Cost</th>
                    <th class="text-center">Lead Time</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="row in outOfStockRows" :key="row.id">
                    <td>
                      <div class="po-item-desc">
                        <span class="font-medium">{{ row.description }}</span>
                        <span class="text-mono text-muted" style="font-size:0.6875rem">{{ row.sku }}</span>
                      </div>
                    </td>
                    <td>{{ row.manufacturer || '—' }}</td>
                    <td class="text-center">{{ row.quantity }}</td>
                    <td class="text-center">{{ row.stockAvailable ?? 0 }}</td>
                    <td class="text-center font-bold">{{ row.stockAvailable != null ? Math.max(0, row.quantity - row.stockAvailable) : row.quantity }}</td>
                    <td class="text-right whitespace-nowrap text-mono">
                      {{ currency }} {{ formatSAR((row.stockAvailable != null ? Math.max(0, row.quantity - row.stockAvailable) : row.quantity) * row.unitCost) }}
                    </td>
                    <td class="text-center">
                      <span class="stock-badge stock-badge--out">{{ row.leadTimeDays || '?' }}d</span>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>

            <div class="po-modal-summary">
              <div class="po-modal-summary-row">
                <span>Total items to procure</span>
                <span class="font-bold">{{ outOfStockRows.reduce((s, r) => s + (r.stockAvailable != null ? Math.max(0, r.quantity - r.stockAvailable) : r.quantity), 0) }} units</span>
              </div>
              <div class="po-modal-summary-row">
                <span>Estimated procurement cost</span>
                <span class="font-bold text-mono">{{ currency }} {{ formatSAR(outOfStockRows.reduce((s, r) => s + (r.stockAvailable != null ? Math.max(0, r.quantity - r.stockAvailable) : r.quantity) * r.unitCost, 0)) }}</span>
              </div>
              <div class="po-modal-summary-row">
                <span>POs to create (grouped by supplier)</span>
                <span class="font-bold">{{ new Set(outOfStockRows.map(r => r.manufacturer || 'Unknown')).size }}</span>
              </div>
            </div>
          </div>
          <div class="modal-footer">
            <button class="btn btn-secondary" @click="showPOModal = false">Cancel</button>
            <button class="btn btn-warning" @click="generatePOFromQuote">
              <ShoppingCart :size="16" /> Create Purchase Orders
            </button>
          </div>
        </div>
      </div>
    </Teleport>
    <ProductPriceHistoryDialog v-if="priceHistoryProduct" v-model:open="showPriceHistoryModal" :product-id="priceHistoryProduct.id" :sku="priceHistoryProduct.sku" :product-name="priceHistoryProduct.name" :customer-id="customerId" :customer-name="customerName" :disabled="locked || !canPrice || fixedBook" @use-price="applyPriceFromHistory" />
  </div>
</template>

<style scoped>
.column-settings { font-size: var(--text-sm); }
.column-settings summary { cursor: pointer; }
.column-settings label { display: inline-flex; align-items: center; gap: var(--space-2); margin: var(--space-3); }
.hide-cost .col-cost, .hide-margin .col-margin, .hide-discount .col-disc, .hide-multiplier .col-mult { display: none; }

.info-link { color: var(--color-primary); text-decoration: none; }
.info-link:hover { text-decoration: underline; }
.version-tag { font-size: var(--text-sm); font-weight: 600; color: var(--color-neutral-500); margin-left: var(--space-2); }
.version-banner { display: flex; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-4); margin-bottom: var(--space-3); border-radius: var(--radius-lg); background: var(--color-warning-50, #fffbeb); border: 1px solid var(--color-warning, #f59e0b); }
.version-banner--info { background: var(--color-neutral-50); border-color: var(--color-neutral-200); font-size: var(--text-sm); }
.version-history { padding: var(--space-3) var(--space-4); margin-bottom: var(--space-3); }
.version-row--open { font-weight: 600; }
.inline-select { font-size: var(--text-xs); padding: 1px 4px; max-width: 130px; border: 1px solid var(--color-neutral-200); border-radius: var(--radius-md); background: transparent; }

.quote-attachments { margin-top: var(--space-6); padding-top: var(--space-5); border-top: 1px solid var(--color-neutral-200); }

.catalog-count { display: inline-flex; align-items: center; gap: 4px; font-size: var(--text-xs); color: var(--color-neutral-500); white-space: nowrap; background: none; border: 0; cursor: pointer; padding: 2px 4px; }
.catalog-count:hover { color: var(--color-neutral-700); }
.catalog-list { margin-top: var(--space-2); background: var(--content-surface); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-lg); max-height: 300px; overflow-y: auto; }
.catalog-error { font-size: var(--text-sm); color: var(--color-danger-dark); background: var(--color-danger-light); padding: var(--space-2) var(--space-3); border-radius: var(--radius-md); margin-bottom: var(--space-3); }

.builder-page { padding: var(--space-6); position: relative; }

/* Toast */
.save-toast { position: fixed; top: var(--space-4); right: var(--space-6); display: flex; align-items: center; gap: var(--space-2); padding: var(--space-3) var(--space-5); background: var(--color-success); color: white; border-radius: var(--radius-lg); font-size: var(--text-sm); font-weight: 500; box-shadow: 0 4px 12px rgba(0,0,0,.15); z-index: 1000; }
.toast-enter-active, .toast-leave-active { transition: all .3s ease; }
.toast-enter-from, .toast-leave-to { opacity: 0; transform: translateY(-12px); }

/* Header */
.builder-header { display: flex; flex-wrap: wrap; gap: var(--space-3); align-items: center; justify-content: space-between; margin-bottom: var(--space-5); }
.builder-header-left { display: flex; align-items: center; gap: var(--space-3); }
.builder-title { font-size: var(--text-2xl); font-weight: 700; color: var(--color-neutral-900); }
.builder-subtitle { display: flex; align-items: center; gap: var(--space-2); margin-top: 2px; font-size: var(--text-sm); }
.builder-header-actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }

/* Info Bar */
.info-bar { display: flex; align-items: flex-end; gap: var(--space-4); padding: var(--space-4) var(--space-5); background: var(--content-surface); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-lg); margin-bottom: var(--space-5); flex-wrap: wrap; }
.info-field { max-width: 100%; min-width: 0; display: flex; flex-direction: column; gap: 2px; }
.info-label { font-size: 0.6875rem; font-weight: 600; color: var(--color-neutral-500); text-transform: uppercase; letter-spacing: .03em; }
.info-value { overflow-wrap: anywhere; display: flex; align-items: center; gap: var(--space-1); font-size: var(--text-sm); color: var(--color-neutral-800); font-weight: 500; }
.info-icon { color: var(--color-neutral-400); }
.info-date { font-size: var(--text-sm); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-sm); padding: 4px 8px; background: transparent; font-family: inherit; color: var(--color-neutral-800); }
.info-select { font-size: var(--text-sm); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-sm); padding: 4px 8px; background: transparent; font-family: inherit; color: var(--color-neutral-800); width: 180px; }

/* Content Layout */
.builder-content { display: grid; grid-template-columns: minmax(0, 1fr) 320px; gap: var(--space-5); align-items: start; }
.builder-content--wide { grid-template-columns: minmax(0, 1fr); }
.panel-toggles { display: flex; gap: var(--space-1); margin-left: auto; align-items: center; }
.summary-strip { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-5); padding: var(--space-3) var(--space-4); background: var(--content-surface); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-lg); font-size: var(--text-sm); color: var(--color-neutral-600); }
.summary-strip strong { color: var(--color-neutral-900); margin-left: 4px; }
.summary-strip .summary-strip-total { color: var(--color-primary); font-size: var(--text-base); }
.fixed-note { display: inline-flex; align-items: center; gap: 3px; font-size: var(--text-xs); color: var(--color-neutral-500); white-space: nowrap; }
.kit-item { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3); padding: var(--space-3) var(--space-4); }
.kit-item:not(:last-child) { border-bottom: 1px solid var(--color-neutral-100); }
.kit-count { width: 72px; text-align: center; }
.builder-main { min-width: 0; display: flex; flex-direction: column; gap: var(--space-4); }

/* Add Panel */
.add-panel { border: 2px dashed var(--color-neutral-200); background: var(--color-neutral-50); }
.add-panel-body { padding: var(--space-4) var(--space-5); }
.add-top-row { display: flex; align-items: center; justify-content: space-between; margin-bottom: var(--space-3); flex-wrap: wrap; gap: var(--space-2); }
.source-tabs { display: flex; gap: var(--space-1); }
.source-tab { display: inline-flex; align-items: center; gap: 4px; padding: 5px 12px; font-size: var(--text-xs); font-weight: 500; border: 1px solid var(--color-neutral-200); border-radius: var(--radius-full); background: var(--content-surface); color: var(--color-neutral-600); cursor: pointer; transition: all .15s; }
.source-tab:hover { border-color: var(--color-primary); color: var(--color-primary); }
.source-tab--active { background: var(--color-primary); color: white; border-color: var(--color-primary); }
.add-special-btns { display: flex; gap: var(--space-1); }
.add-search-row { display: flex; gap: var(--space-3); align-items: stretch; }
.add-search-wrapper { flex: 1; min-width: 0; position: relative; }
.quick-add { min-width: 0; max-width: 100%; display: flex; align-items: center; gap: var(--space-1); width: 280px; flex-shrink: 0; position: relative; }
.quick-icon { position: absolute; left: 10px; color: var(--color-warning); pointer-events: none; z-index: 1; }
.quick-input { width: 100%; min-width: 0; padding-left: 30px !important; font-family: var(--font-mono); font-size: var(--text-xs); }

/* Dropdown */
.product-dropdown { position: absolute; top: 100%; left: 0; right: 0; margin-top: 4px; background: var(--content-surface); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-lg); box-shadow: 0 8px 24px rgba(0,0,0,.12); max-height: 360px; overflow-y: auto; z-index: 50; }
.dd-item { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3); width: 100%; min-width: 0; padding: var(--space-3) var(--space-4); border: none; background: none; cursor: pointer; text-align: left; transition: background .1s; }
.dd-item:hover { background: var(--color-primary-light, #eff6ff); }
.dd-item:not(:last-child) { border-bottom: 1px solid var(--color-neutral-100); }
.dd-main { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); flex: 1 1 18rem; min-width: 0; }
.dd-sku { max-width: 100%; overflow-wrap: anywhere; font-family: var(--font-mono); font-size: var(--text-xs); font-weight: 600; color: var(--color-primary); background: var(--color-primary-light, #eff6ff); padding: 2px 6px; border-radius: var(--radius-sm); }
.dd-name { flex: 1 1 12rem; min-width: 0; overflow-wrap: anywhere; font-size: var(--text-sm); color: var(--color-neutral-800); }
.dd-meta { flex-basis: 100%; overflow-wrap: anywhere; font-size: var(--text-xs); color: var(--color-neutral-500); }
.dd-right { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); }
.dd-price { font-family: var(--font-mono); font-size: var(--text-xs); color: var(--color-neutral-600); white-space: nowrap; }
.dd-stock { display: inline-flex; align-items: center; gap: 4px; font-size: var(--text-xs); white-space: nowrap; }
.dd-stock-dot { width: 7px; height: 7px; border-radius: 50%; }
.dd-stock--in { color: var(--color-success); }
.dd-stock--in .dd-stock-dot { background: var(--color-success); }
.dd-stock--out { color: var(--color-warning); }
.dd-stock--out .dd-stock-dot { background: var(--color-warning); }
.dd-empty { padding: 0; }
.dd-empty-inner { display: flex; align-items: center; gap: var(--space-2); padding: var(--space-4); font-size: var(--text-sm); color: var(--color-neutral-400); }

/* Tabs */
.tabs { display: flex; gap: var(--space-1); border-bottom: 2px solid var(--color-neutral-200); }
.tab { display: inline-flex; align-items: center; gap: 4px; padding: var(--space-2) var(--space-3); font-size: var(--text-sm); font-weight: 500; color: var(--color-neutral-500); background: none; border: none; border-bottom: 2px solid transparent; margin-bottom: -2px; cursor: pointer; transition: all .15s; white-space: nowrap; }
.tab:hover { color: var(--color-neutral-700); }
.tab--active { color: var(--color-primary); border-bottom-color: var(--color-primary); }
.tab-count { font-size: var(--text-xs); background: var(--color-neutral-100); color: var(--color-neutral-600); padding: 0 6px; border-radius: var(--radius-full); font-weight: 600; }
.tab--active .tab-count { background: var(--color-primary-light, #eff6ff); color: var(--color-primary); }

/* Table */
.table-wrap { overflow-x: auto; }
.builder-table { width: 100%; border-collapse: separate; border-spacing: 0; }
.builder-table th { padding: 8px 10px; font-size: var(--text-xs); font-weight: 600; text-transform: uppercase; letter-spacing: .04em; color: var(--color-neutral-500); background: var(--color-neutral-50); border-bottom: 1px solid var(--color-neutral-200); white-space: nowrap; }
.builder-table td { padding: 5px 10px; vertical-align: middle; border-bottom: 1px solid var(--color-neutral-100); font-size: var(--text-sm); }
.col-grip { width: 28px; text-align: center; }
.col-num { width: 32px; text-align: center; }
.col-type { width: 32px; text-align: center; }
.col-qty { width: 70px; }
.col-mult { width: 54px; }
.col-price { width: 110px; }
.col-disc { width: 80px; }
.col-total { width: 130px; }
.col-margin { width: 70px; }
.col-opt { width: 36px; text-align: center; }
.col-actions { width: 60px; }

.drag-handle { color: var(--color-neutral-300); cursor: grab; }
.item-row:hover .drag-handle { color: var(--color-neutral-500); }
.item-row:hover { background: var(--color-neutral-50); }

.item-row--optional { opacity: .55; }
.item-row--optional td { background: repeating-linear-gradient(45deg, transparent, transparent 10px, rgba(0,0,0,.02) 10px, rgba(0,0,0,.02) 20px); }
.item-row--selected-optional { background: var(--color-primary-light, #eff6ff); }

/* Source Icons */
.source-icon--product { color: var(--color-primary); }
.source-icon--service { color: var(--color-warning); }
.source-icon--recurring { color: var(--color-success); }
.source-icon--write-in { color: var(--color-neutral-500); }

/* Description Cell */
.desc-cell { display: flex; flex-direction: column; gap: 1px; }
.desc-meta { display: flex; align-items: center; gap: var(--space-2); flex-wrap: wrap; }
.cell-sku { font-family: var(--font-mono); font-size: 0.6875rem; color: var(--color-primary); background: var(--color-primary-light, #eff6ff); padding: 0 4px; border-radius: 3px; }
.cell-writein { font-size: 0.6875rem; color: var(--color-neutral-500); background: var(--color-neutral-100); padding: 0 4px; border-radius: 3px; font-style: italic; }
.cell-mfr { font-size: 0.6875rem; color: var(--color-neutral-400); }
.cell-rate { font-size: 0.6875rem; color: var(--color-warning); background: var(--color-warning-light); padding: 0 4px; border-radius: 3px; }
/* Stock Badges */
.stock-badge { display: inline-flex; align-items: center; gap: 3px; font-size: 0.6875rem; font-weight: 600; padding: 1px 6px; border-radius: var(--radius-full); white-space: nowrap; }
.stock-badge--in { background: var(--color-success-light); color: var(--color-success); }
.stock-badge--low { background: var(--color-warning-light); color: var(--color-warning-dark, #92400e); }
.stock-badge--out { background: var(--color-danger-light, #fef2f2); color: var(--color-danger); }

/* Inline Inputs */
.inline-input { width: 100%; padding: 3px 6px; font-size: var(--text-sm); font-family: var(--font-mono); border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; color: var(--color-neutral-800); transition: all .15s; outline: none; }
.inline-input:hover { border-color: var(--color-neutral-200); background: var(--content-surface); }
.inline-input:focus { border-color: var(--color-primary); background: var(--content-surface); box-shadow: 0 0 0 2px rgba(37,99,235,.15); }
.inline-input--desc { min-width: 200px; font-family: inherit; font-weight: 500; }
.inline-input--num { text-align: center; width: 60px; }
.inline-input--price { text-align: right; width: 100px; }
.inline-input--disc { text-align: right; width: 56px; padding-right: 16px; }
.disc-wrap { position: relative; display: inline-flex; align-items: center; }
.disc-sym { position: absolute; right: 4px; font-size: var(--text-xs); color: var(--color-neutral-400); pointer-events: none; }

/* Optional button */
.opt-btn { width: 28px; height: 28px; display: flex; align-items: center; justify-content: center; border: none; background: transparent; color: var(--color-neutral-300); cursor: pointer; border-radius: var(--radius-sm); transition: all .15s; }
.opt-btn:hover { background: var(--color-neutral-100); color: var(--color-neutral-600); }
.opt-btn--active { color: var(--color-warning); }

.row-actions { display: flex; gap: 2px; }

/* Special Rows */
.heading-row td { background: var(--color-neutral-100) !important; border-bottom-color: var(--color-neutral-200) !important; }
.heading-input { width: 100%; padding: 4px 8px; font-size: var(--text-sm); font-weight: 700; text-transform: uppercase; letter-spacing: .04em; color: var(--color-neutral-700); border: none; background: transparent; outline: none; }
.heading-input:focus { background: var(--content-surface); border-radius: var(--radius-sm); }

.comment-row td { background: var(--color-warning-light, #fffbeb) !important; }
.comment-input { width: 100%; padding: 4px 8px; font-size: var(--text-sm); font-style: italic; color: var(--color-neutral-600); border: none; background: transparent; outline: none; }
.comment-input:focus { background: var(--content-surface); border-radius: var(--radius-sm); }

.subtotal-row td { background: var(--color-neutral-50) !important; border-top: 2px solid var(--color-neutral-300) !important; font-weight: 600; }
.subtotal-label { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-sm); color: var(--color-neutral-600); text-transform: uppercase; letter-spacing: .03em; }
.subtotal-value { font-family: var(--font-mono); font-size: var(--text-sm); font-weight: 700; color: var(--color-neutral-800); }

/* Summary Panel */
.builder-summary { position: sticky; top: calc(var(--header-height, 64px) + var(--space-6)); }
.summary-card .card-body { padding: var(--space-5); }
.summary-title { font-size: var(--text-sm); font-weight: 600; color: var(--color-neutral-700); text-transform: uppercase; letter-spacing: .04em; margin-bottom: var(--space-4); }

.breakdown { display: flex; flex-direction: column; gap: var(--space-1); margin-bottom: var(--space-3); }
.breakdown-row { display: flex; justify-content: space-between; align-items: center; font-size: var(--text-xs); color: var(--color-neutral-600); padding: 3px 0; }
.breakdown-label { display: flex; align-items: center; gap: 4px; }

.summary-divider { height: 1px; background: var(--color-neutral-200); margin: var(--space-2) 0; }
.summary-rows { display: flex; flex-direction: column; }
.summary-row { display: flex; justify-content: space-between; align-items: center; padding: var(--space-2) 0; font-size: var(--text-sm); color: var(--color-neutral-600); }
.summary-row--sub { padding-top: var(--space-3); border-top: 1px solid var(--color-neutral-200); }
.summary-row--total { padding-top: var(--space-3); margin-top: var(--space-1); border-top: 2px solid var(--color-neutral-300); }
.summary-row--input { flex-wrap: wrap; }
.summary-grand { font-size: var(--text-lg); font-weight: 700; color: var(--color-primary); font-family: var(--font-mono); }

.disc-label { display: flex; align-items: center; gap: var(--space-2); }
.disc-input-wrap { position: relative; display: inline-flex; align-items: center; }
.disc-input { width: 56px; padding: 3px 18px 3px 6px; font-size: var(--text-sm); font-family: var(--font-mono); text-align: right; border: 1px solid var(--color-neutral-200); border-radius: var(--radius-sm); outline: none; }
.disc-input:focus { border-color: var(--color-primary); }
.disc-input-sym { position: absolute; right: 6px; font-size: var(--text-xs); color: var(--color-neutral-400); pointer-events: none; }

.cost-section { margin-top: var(--space-4); padding-top: var(--space-3); border-top: 1px solid var(--color-neutral-200); }
.cost-title { font-size: var(--text-xs); font-weight: 600; text-transform: uppercase; letter-spacing: .04em; color: var(--color-neutral-500); margin-bottom: var(--space-2); }
.margin-bar-track { width: 100%; height: 6px; background: var(--color-neutral-200); border-radius: 3px; margin-top: var(--space-2); overflow: hidden; }
.margin-bar-fill { height: 100%; border-radius: 3px; transition: width .4s ease; }
.margin-bar-fill.margin-high { background: var(--color-success); }
.margin-bar-fill.margin-medium { background: var(--color-warning); }
.margin-bar-fill.margin-low { background: var(--color-danger); }

/* Approval Warning */
.approval-warn { display: flex; gap: var(--space-3); padding: var(--space-3) var(--space-4); background: var(--color-warning-light); border: 1px solid var(--color-warning); border-radius: var(--radius-md); margin-top: var(--space-4); font-size: var(--text-sm); color: var(--color-neutral-800); }
.approval-warn strong { display: block; margin-bottom: 2px; }
.approval-reason { font-size: var(--text-xs); color: var(--color-neutral-600); margin: 0; }

.summary-actions { margin-top: var(--space-5); display: flex; flex-direction: column; gap: var(--space-2); }
.summary-action-btn { width: 100%; justify-content: center; }
.summary-secondary { display: flex; gap: var(--space-2); }
.summary-secondary .btn { flex: 1; justify-content: center; }

/* Builder Tabs */
.builder-tabs { display: flex; overflow-x: auto; gap: var(--space-1); border-bottom: 2px solid var(--color-neutral-200); margin-bottom: var(--space-5); }
.builder-tab { display: inline-flex; align-items: center; gap: var(--space-2); padding: var(--space-3) var(--space-4); font-size: var(--text-sm); font-weight: 500; color: var(--color-neutral-500); background: none; border: none; border-bottom: 2px solid transparent; margin-bottom: -2px; cursor: pointer; transition: all .15s; white-space: nowrap; }
.builder-tab:hover { color: var(--color-neutral-700); }
.builder-tab--active { color: var(--color-primary); border-bottom-color: var(--color-primary); }
.builder-tab-count { font-size: var(--text-xs); background: var(--color-neutral-100); color: var(--color-neutral-600); padding: 0 6px; border-radius: var(--radius-full); font-weight: 600; }
.builder-tab--active .builder-tab-count { background: var(--color-primary-light, #eff6ff); color: var(--color-primary); }

/* Spotlight Search */
.spotlight-bar { display: flex; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-4); background: var(--color-neutral-50); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-md); margin-bottom: var(--space-3); }
.spotlight-icon { color: var(--color-neutral-400); flex-shrink: 0; }
.spotlight-input { flex: 1; border: none; background: transparent; font-size: var(--text-sm); color: var(--color-neutral-800); outline: none; font-family: inherit; }
.spotlight-input::placeholder { color: var(--color-neutral-400); }
.spotlight-count { font-size: var(--text-xs); color: var(--color-neutral-500); white-space: nowrap; font-weight: 500; }
.item-row--spotlight-dim { opacity: 0.2; transition: opacity .2s; }
.item-row--spotlight-match { background: var(--color-primary-light, #eff6ff) !important; }

/* Tab Content Panel */
.tab-content-panel { max-width: 1000px; }

/* Addresses */
.addresses-grid { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-5); }
.address-card-header { display: flex; align-items: center; justify-content: space-between; padding: var(--space-4) var(--space-5); border-bottom: 1px solid var(--color-neutral-200); }
.address-card-title { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-sm); font-weight: 600; color: var(--color-neutral-700); text-transform: uppercase; letter-spacing: .03em; }
.address-card-body { padding: var(--space-5); display: flex; flex-direction: column; gap: var(--space-4); }
.form-row { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-4); }

/* Notes */
.notes-grid { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-5); }
.notes-card--full { grid-column: 1 / -1; }
.notes-card-header { display: flex; align-items: center; justify-content: space-between; padding: var(--space-3) var(--space-5); border-bottom: 1px solid var(--color-neutral-200); }
.notes-card-title { font-size: var(--text-sm); font-weight: 600; color: var(--color-neutral-700); }
.notes-hint { font-size: var(--text-xs); color: var(--color-neutral-400); font-style: italic; }
.notes-hint--private { color: var(--color-warning); font-weight: 500; font-style: normal; }
.notes-card-body { padding: var(--space-4) var(--space-5); }
.notes-textarea { width: 100%; resize: vertical; font-family: inherit; line-height: 1.6; }
.notes-textarea--lg { min-height: 180px; }

/* Procurement Section (Summary Panel) */
.procurement-section { margin-top: var(--space-4); padding: var(--space-3) var(--space-4); background: var(--color-warning-light); border: 1px solid var(--color-warning); border-radius: var(--radius-md); }
.procurement-title { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-xs); font-weight: 600; text-transform: uppercase; letter-spacing: .03em; color: var(--color-warning-dark, #92400e); margin-bottom: var(--space-3); }
.procurement-items { display: flex; flex-direction: column; gap: var(--space-2); margin-bottom: var(--space-3); }
.procurement-item { display: flex; justify-content: space-between; align-items: center; gap: var(--space-2); }
.procurement-item-info { min-width: 0; flex: 1; }
.procurement-item-name { display: block; font-size: var(--text-xs); font-weight: 500; color: var(--color-neutral-800); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.procurement-item-meta { font-size: 0.625rem; color: var(--color-neutral-500); }
.procurement-btn { width: 100%; justify-content: center; }

.stock-ok { display: flex; align-items: center; gap: var(--space-2); padding: var(--space-3) var(--space-4); background: var(--color-success-light); border-radius: var(--radius-md); margin-top: var(--space-4); font-size: var(--text-xs); font-weight: 500; color: var(--color-success); }

/* PO Modal */
.po-modal-desc { font-size: var(--text-sm); color: var(--color-neutral-600); margin-bottom: var(--space-4); line-height: var(--leading-relaxed); }
.po-items-table { margin-bottom: var(--space-4); }
.po-item-desc { display: flex; flex-direction: column; gap: 1px; }
.po-modal-summary { background: var(--color-neutral-50); border: 1px solid var(--color-neutral-200); border-radius: var(--radius-lg); padding: var(--space-3) var(--space-4); }
.po-modal-summary-row { display: flex; justify-content: space-between; padding: var(--space-1) 0; font-size: var(--text-sm); color: var(--color-neutral-600); }

/* Dropdown item wrapper for price history button */
.dd-item-wrap { display: flex; align-items: stretch; }
.dd-item-wrap .dd-item { flex: 1; border-radius: var(--radius-md) 0 0 var(--radius-md); }
.dd-history-btn {
  display: flex; align-items: center; justify-content: center;
  width: 34px; background: var(--color-neutral-50); border: none; border-left: 1px solid var(--color-neutral-200);
  color: var(--color-neutral-500); cursor: pointer; transition: all .15s; flex-shrink: 0;
  border-radius: 0 var(--radius-md) var(--radius-md) 0;
}
.dd-history-btn:hover { background: var(--color-primary-50); color: var(--color-primary); }

/* Customer price history Button on rows */
.price-history-btn { color: var(--color-neutral-400); }
.price-history-btn:hover { color: var(--color-primary) !important; background: var(--color-primary-50) !important; }

/* Responsive */
@media (max-width: 1200px) {
  .builder-content { grid-template-columns: 1fr; }
  .builder-summary { position: static; }
}
@media (max-width: 768px) {
  .builder-page { padding: var(--space-3); }
  .info-bar { flex-direction: column; align-items: stretch; }
  .info-select { width: 100%; }
  .tabs { flex-wrap: wrap; }
  .builder-header-left { min-width: 0; }
  .builder-subtitle { flex-wrap: wrap; }
  .add-search-row { flex-direction: column; }
  .quick-add { width: 100%; }
  .source-tabs { flex-wrap: wrap; }
  .addresses-grid { grid-template-columns: 1fr; }
  .notes-grid { grid-template-columns: 1fr; }
  .form-row { grid-template-columns: 1fr; }
}
@media (max-width: 700px) { .builder-tabs { flex-wrap: wrap; } }
</style>
