export interface StoreSettings {
  outlet_name: string;
  outlet_tagline: string;
  address: string;
  phone: string;
  timezone: string;
  tax_rate_percent: number;
  service_charge_percent: number;
  packaging_fee_amount: number;
  rounding_unit: number;
  qris_expiry_minutes: number;
  cash_expiry_minutes: number;
  require_payment_before_kitchen_qris: boolean;
  require_payment_before_kitchen_cash: boolean;
  require_open_shift_for_qr: boolean;
  max_pending_orders_per_table: number;
  allow_negative_stock: boolean;
}

export interface TableInfo {
  id: string;
  code: string;
  name: string;
  capacity: number;
  status: 'AVAILABLE' | 'OCCUPIED' | 'NEEDS_CLEANING' | 'MAINTENANCE';
  is_active: boolean;
  active_session_id?: string;
}

export interface QRContextResponse {
  table: TableInfo;
  store: StoreSettings;
  has_active_session: boolean;
  is_store_open: boolean;
}

export interface MenuCategory {
  id: string;
  name: string;
  slug: string;
  sort_order: number;
}

export interface ModifierOption {
  id: string;
  group_id: string;
  name: string;
  price_delta: number;
  is_available: boolean;
  sort_order: number;
}

export interface ModifierGroup {
  id: string;
  name: string;
  selection_type: 'SINGLE' | 'MULTIPLE';
  is_required: boolean;
  min_select: number;
  max_select: number;
  sort_order: number;
  options: ModifierOption[];
}

export interface MenuItem {
  id: string;
  category_id: string;
  sku: string;
  name: string;
  description: string;
  base_price: number;
  image_url: string;
  prep_time_minutes: number;
  is_available: boolean;
  sort_order: number;
  modifier_groups: ModifierGroup[];
}

export interface MenuCatalogResponse {
  categories: MenuCategory[];
  menus: MenuItem[];
}

export type OrderType = 'DINE_IN' | 'TAKEAWAY';
export type PaymentMethod = 'QRIS' | 'CASH';

export interface CreateOrderItemPayload {
  menu_id: string;
  quantity: number;
  modifier_option_ids: string[];
  item_note: string;
}

export interface CreateCustomerOrderPayload {
  qr_token?: string;
  order_type: OrderType;
  payment_method: PaymentMethod;
  customer_name: string;
  customer_note: string;
  items: CreateOrderItemPayload[];
}

export interface OrderItemModifierView {
  id: string;
  group_name: string;
  option_name: string;
  price_delta: number;
}

export interface OrderItemView {
  id: string;
  menu_id: string;
  menu_name: string;
  base_price: number;
  quantity: number;
  modifiers_total: number;
  line_subtotal: number;
  final_amount: number;
  item_note: string;
  status: 'NEW' | 'COOKING' | 'READY' | 'SERVED' | 'CANCELLED';
  prep_time_minutes: number;
  modifiers: OrderItemModifierView[];
}

export interface OrderView {
  id: string;
  order_number: string;
  order_token?: string;
  order_type: OrderType;
  source: 'CUSTOMER_QR' | 'CASHIER_WALK_IN';
  table_code?: string;
  table_name?: string;
  table_session_id?: string;
  customer_name: string;
  customer_note: string;
  status: 'WAITING_PAYMENT' | 'NEW' | 'COOKING' | 'READY' | 'SERVED' | 'CANCELLED';
  payment_status:
    | 'UNPAID'
    | 'PARTIALLY_PAID'
    | 'PAID'
    | 'EXPIRED'
    | 'PARTIALLY_REFUNDED'
    | 'REFUNDED'
    | 'REQUIRES_REVIEW';
  payment_method: PaymentMethod;
  subtotal_amount: number;
  discount_amount: number;
  tax_rate_percent: number;
  tax_amount: number;
  service_charge_percent: number;
  service_charge_amount: number;
  packaging_fee_amount: number;
  total_amount: number;
  expires_at?: string;
  created_at: string;
  items: OrderItemView[];
}

export interface PaginatedOrdersResponse {
  items: OrderView[];
  page: number;
  limit: number;
  total: number;
  total_pages: number;
}

export interface StaffPrincipal {
  user_id: string;
  username: string;
  full_name: string;
  role_code: 'DEVELOPER' | 'OWNER' | 'CASHIER' | 'KITCHEN';
  role_name: string;
  permissions: string[];
}

export interface LoginResponse {
  user: StaffPrincipal;
  expires_at: string;
}
