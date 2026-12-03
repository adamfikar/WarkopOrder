export interface SavedOrderSummary {
  order_token: string;
  order_number: string;
  table_code: string;
  table_name: string;
  total_amount: number;
  created_at: string;
}

const STORAGE_KEY = 'warkop_customer_orders_v1';
const MAX_SAVED_ORDERS = 20;

export function getSavedCustomerOrders(tableCode?: string): SavedOrderSummary[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    const list = parsed.filter(
      (x): x is SavedOrderSummary =>
        typeof x === 'object' &&
        x !== null &&
        typeof x.order_token === 'string' &&
        typeof x.order_number === 'string',
    );
    if (tableCode) {
      return list.filter((o) => (o.table_code || '') === tableCode);
    }
    return list;
  } catch {
    return [];
  }
}

export function saveCustomerOrder(entry: SavedOrderSummary): SavedOrderSummary[] {
  const existing = getSavedCustomerOrders().filter((o) => o.order_token !== entry.order_token);
  const next = [entry, ...existing].slice(0, MAX_SAVED_ORDERS);
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
  } catch {
    // Ignore storage quota errors in private browsing
  }
  return next;
}
