import { create } from 'zustand';
import type { MenuItem, ModifierOption, OrderType, PaymentMethod } from '@/shared/types/api';

export interface CartItem {
  key: string;
  menu: MenuItem;
  quantity: number;
  selectedOptions: ModifierOption[];
  itemNote: string;
}

interface CartState {
  qrToken: string;
  orderType: OrderType;
  paymentMethod: PaymentMethod;
  customerName: string;
  customerNote: string;
  items: CartItem[];
  setQRToken: (token: string) => void;
  setOrderType: (type: OrderType) => void;
  setPaymentMethod: (method: PaymentMethod) => void;
  setCustomerName: (name: string) => void;
  setCustomerNote: (note: string) => void;
  addItem: (menu: MenuItem, quantity: number, selectedOptions: ModifierOption[], itemNote: string) => void;
  updateQty: (key: string, delta: number) => void;
  removeItem: (key: string) => void;
  clearCart: () => void;
}

function buildCartKey(menuId: string, options: ModifierOption[], note: string): string {
  const optIds = options
    .map((o) => o.id)
    .sort()
    .join(',');
  return `${menuId}|${optIds}|${note.trim().toLowerCase()}`;
}

export const useCartStore = create<CartState>((set) => ({
  qrToken: '',
  orderType: 'DINE_IN',
  paymentMethod: 'QRIS',
  customerName: '',
  customerNote: '',
  items: [],

  setQRToken: (qrToken) => set({ qrToken }),
  setOrderType: (orderType) => set({ orderType }),
  setPaymentMethod: (paymentMethod) => set({ paymentMethod }),
  setCustomerName: (customerName) => set({ customerName }),
  setCustomerNote: (customerNote) => set({ customerNote }),

  addItem: (menu, quantity, selectedOptions, itemNote) =>
    set((state) => {
      const key = buildCartKey(menu.id, selectedOptions, itemNote);
      const existing = state.items.find((it) => it.key === key);
      if (existing) {
        return {
          items: state.items.map((it) =>
            it.key === key ? { ...it, quantity: Math.min(50, it.quantity + quantity) } : it,
          ),
        };
      }
      return {
        items: [
          ...state.items,
          { key, menu, quantity, selectedOptions, itemNote: itemNote.trim() },
        ],
      };
    }),

  updateQty: (key, delta) =>
    set((state) => ({
      items: state.items
        .map((it) => (it.key === key ? { ...it, quantity: it.quantity + delta } : it))
        .filter((it) => it.quantity > 0),
    })),

  removeItem: (key) =>
    set((state) => ({
      items: state.items.filter((it) => it.key !== key),
    })),

  clearCart: () => set({ items: [], customerNote: '' }),
}));

export function calcCartItemUnitPrice(item: CartItem): number {
  const modTotal = item.selectedOptions.reduce((sum, o) => sum + o.price_delta, 0);
  return item.menu.base_price + modTotal;
}

export function calcCartSubtotal(items: CartItem[]): number {
  return items.reduce((sum, item) => sum + calcCartItemUnitPrice(item) * item.quantity, 0);
}
