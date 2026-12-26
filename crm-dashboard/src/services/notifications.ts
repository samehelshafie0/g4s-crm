// What each alert says and where it leads. The API sends only a type and a
// count, and only for work the signed-in user is allowed to do.
export interface NotificationItem { type: string; severity: 'action' | 'warning' | 'danger'; count: number; reference?: string }
export interface NotificationView extends NotificationItem { text: string; to: string }

const day = (offset: number, now: Date) => {
  const date = new Date(now)
  date.setDate(date.getDate() + offset)
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

// [one, many, link]
const kinds: Record<string, [string, string, (now: Date) => string]> = {
  'quotes-to-approve': ['quote is waiting for your approval', 'quotes are waiting for your approval', () => '/quotes?status=pending-approval'],
  'quotes-to-send': ['approved quote has not been sent to the customer', 'approved quotes have not been sent to customers', () => '/quotes?status=approved'],
  'quotes-expired': ['sent quote has passed its validity date', 'sent quotes have passed their validity date', now => `/quotes?status=sent&validTo=${day(-1, now)}`],
  'quotes-expiring': ['sent quote expires within 7 days', 'sent quotes expire within 7 days', now => `/quotes?status=sent&validFrom=${day(0, now)}&validTo=${day(7, now)}`],
  'orders-to-approve': ['purchase order is waiting for approval', 'purchase orders are waiting for approval', () => '/procurement?status=pending-approval'],
  'orders-late': ['purchase order is past its delivery date', 'purchase orders are past their delivery date', () => '/procurement?status=late'],
  'stock-low': ['item is at or below its reorder level', 'items are at or below their reorder level', () => '/inventory?stock=reorder'],
  'jobs-unassigned': ['won job has no project manager', 'won jobs have no project manager', () => '/delivery?status=unassigned'],
  'jobs-overdue': ['job is past its target date', 'jobs are past their target date', () => '/delivery?status=late'],
  'contracts-to-activate': ['contract is waiting for approval', 'contracts are waiting for approval', () => '/contracts?status=pending-approval'],
  'contracts-expiring': ['contract expires within 30 days', 'contracts expire within 30 days', () => '/contracts?status=expiring'],
}

/** Alerts ready to show. A type this version does not know is left out. */
export function describeNotifications(items: NotificationItem[], now = new Date()): NotificationView[] {
  return items.flatMap(item => {
    const kind = kinds[item.type]
    if (!kind) return []
    const [one, many, link] = kind
    return [{ ...item, text: item.count === 1 ? `${item.reference ? `${item.reference}: ` : ''}${item.reference ? one : `1 ${one}`}` : `${item.count} ${many}`, to: link(now) }]
  })
}
