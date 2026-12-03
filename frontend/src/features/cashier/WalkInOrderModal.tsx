import { useEffect, useMemo, useRef, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Minus, Plus, Search, Trash2, X } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type {
  MenuCatalogResponse,
  MenuItem,
  ModifierOption,
  OrderType,
  OrderView,
  PaymentMethod,
  TableInfo,
} from '@/shared/types/api';
import { formatRupiah } from '@/shared/utils/format';
import { ModifierSheet } from '@/features/customer/ModifierSheet';

interface WalkInItem {
  key: string;
  menu: MenuItem;
  quantity: number;
  options: ModifierOption[];
  note: string;
}

interface WalkInOrderModalProps {
  open: boolean;
  onClose: () => void;
  tables: TableInfo[];
  onCreated: (order: OrderView) => void;
}

export function WalkInOrderModal({ open, onClose, tables, onCreated }: WalkInOrderModalProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const queryClient = useQueryClient();

  const [orderType, setOrderType] = useState<OrderType>('DINE_IN');
  const [tableId, setTableId] = useState<string>('');
  const [paymentMethod, setPaymentMethod] = useState<PaymentMethod>('CASH');
  const [payCashNow, setPayCashNow] = useState(true);
  const [receivedAmount, setReceivedAmount] = useState('');
  const [customerName, setCustomerName] = useState('');
  const [search, setSearch] = useState('');
  const [items, setItems] = useState<WalkInItem[]>([]);
  const [activeMenu, setActiveMenu] = useState<MenuItem | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  const menuQuery = useQuery({
    queryKey: ['public-menu'],
    queryFn: () => apiRequest<MenuCatalogResponse>('/api/v1/public/menu'),
    enabled: open,
  });

  useEffect(() => {
    const d = dialogRef.current;
    if (!d) return;
    if (open) {
      setErrorMsg('');
      if (!d.open) d.showModal();
    } else if (d.open) {
      d.close();
    }
  }, [open]);

  const filteredMenus = useMemo(() => {
    const q = search.trim().toLowerCase();
    return (menuQuery.data?.menus ?? []).filter(
      (m) => m.is_available && (!q || m.name.toLowerCase().includes(q)),
    );
  }, [menuQuery.data, search]);

  const subtotal = useMemo(
    () =>
      items.reduce(
        (sum, it) =>
          sum +
          (it.menu.base_price + it.options.reduce((s, o) => s + o.price_delta, 0)) * it.quantity,
        0,
      ),
    [items],
  );

  function addItem(menu: MenuItem, qty: number, options: ModifierOption[], note: string) {
    const key = `${menu.id}|${options
      .map((o) => o.id)
      .sort()
      .join(',')}|${note.trim().toLowerCase()}`;
    setItems((prev) => {
      const existing = prev.find((p) => p.key === key);
      if (existing) {
        return prev.map((p) => (p.key === key ? { ...p, quantity: p.quantity + qty } : p));
      }
      return [...prev, { key, menu, quantity: qty, options, note: note.trim() }];
    });
  }

  function handleQuickTapMenu(m: MenuItem) {
    if (m.modifier_groups.length > 0) {
      setActiveMenu(m);
    } else {
      addItem(m, 1, [], '');
    }
  }

  async function handleSubmit() {
    if (items.length === 0 || submitting) return;
    if (orderType === 'DINE_IN' && !tableId) {
      setErrorMsg('Pilih meja terlebih dahulu untuk pesanan Makan di Tempat.');
      return;
    }

    const numericReceived = Number(receivedAmount || 0);
    if (paymentMethod === 'CASH' && payCashNow && numericReceived < subtotal) {
      setErrorMsg('Nominal tunai diterima kurang dari subtotal.');
      return;
    }

    setSubmitting(true);
    setErrorMsg('');
    try {
      const created = await apiRequest<OrderView>('/api/v1/orders/walk-in', {
        method: 'POST',
        body: JSON.stringify({
          order_type: orderType,
          table_id: orderType === 'DINE_IN' ? tableId : null,
          payment_method: paymentMethod,
          pay_cash_now: paymentMethod === 'CASH' && payCashNow,
          received_amount: paymentMethod === 'CASH' && payCashNow ? numericReceived : 0,
          customer_name: customerName.trim(),
          customer_note: '',
          items: items.map((it) => ({
            menu_id: it.menu.id,
            quantity: it.quantity,
            modifier_option_ids: it.options.map((o) => o.id),
            item_note: it.note,
          })),
        }),
      });
      setItems([]);
      setCustomerName('');
      setReceivedAmount('');
      queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
      queryClient.invalidateQueries({ queryKey: ['staff-tables'] });
      queryClient.invalidateQueries({ queryKey: ['kitchen-queue'] });
      onCreated(created);
      onClose();
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : 'Gagal membuat pesanan walk-in.');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <>
      <dialog
        ref={dialogRef}
        className="m-auto w-[96vw] max-w-4xl rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-0 backdrop:bg-[#241913]/60"
        onCancel={(e) => {
          e.preventDefault();
          onClose();
        }}
      >
        <div className="flex max-h-[90vh] flex-col">
          {/* Header */}
          <div className="flex items-center justify-between border-b border-[#E4D8C8] px-5 py-3.5">
            <div>
              <h2 className="text-base font-extrabold text-[#2C1E16]">Buat Pesanan Walk-in</h2>
              <p className="text-xs text-[#756458]">Untuk pelanggan yang pesan langsung di kasir</p>
            </div>
            <button
              type="button"
              onClick={onClose}
              className="flex h-8 w-8 items-center justify-center rounded-lg border border-[#E4D8C8] bg-[#FAF7F2] text-[#5C3D2E]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          <div className="grid flex-1 overflow-hidden md:grid-cols-12">
            {/* Left: Menu Picker */}
            <div className="flex flex-col overflow-hidden border-b border-[#E4D8C8] p-4 md:col-span-7 md:border-b-0 md:border-r">
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-1/2 h-4 w-4 -translate-y-1/2 text-[#8C7A6B]" />
                <input
                  type="search"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Cari menu..."
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] pl-9 pr-3 text-sm focus:border-[#5C3D2E] focus:bg-white focus:outline-none"
                />
              </div>

              <div className="mt-3 grid flex-1 grid-cols-1 gap-2 overflow-y-auto pr-1 sm:grid-cols-2">
                {filteredMenus.map((m) => (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => handleQuickTapMenu(m)}
                    className="flex flex-col justify-between rounded-xl border border-[#E4D8C8] bg-[#FAF7F2]/70 p-3 text-left transition-colors hover:border-[#B8502C] hover:bg-[#FDF2EC]"
                  >
                    <p className="text-xs font-bold text-[#2C1E16]">{m.name}</p>
                    <div className="mt-2 flex items-center justify-between">
                      <span className="font-num text-xs font-bold text-[#5C3D2E]">
                        {formatRupiah(m.base_price)}
                      </span>
                      {m.modifier_groups.length > 0 && (
                        <span className="text-[10px] font-semibold text-[#B8502C]">+ opsi</span>
                      )}
                    </div>
                  </button>
                ))}
              </div>
            </div>

            {/* Right: Cart & Payment */}
            <div className="flex flex-col overflow-y-auto bg-[#FAF7F2]/60 p-4 md:col-span-5">
              {/* Order Type & Table */}
              <div className="grid grid-cols-2 gap-1.5 rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] p-1">
                <button
                  type="button"
                  onClick={() => setOrderType('DINE_IN')}
                  className={`h-8 rounded-lg text-xs font-bold ${
                    orderType === 'DINE_IN' ? 'bg-[#2C1E16] text-white' : 'text-[#5C3D2E]'
                  }`}
                >
                  Dine-in
                </button>
                <button
                  type="button"
                  onClick={() => setOrderType('TAKEAWAY')}
                  className={`h-8 rounded-lg text-xs font-bold ${
                    orderType === 'TAKEAWAY' ? 'bg-[#2C1E16] text-white' : 'text-[#5C3D2E]'
                  }`}
                >
                  Takeaway
                </button>
              </div>

              {orderType === 'DINE_IN' && (
                <select
                  value={tableId}
                  onChange={(e) => setTableId(e.target.value)}
                  className="mt-2.5 h-10 w-full rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-3 text-xs font-semibold text-[#2C1E16]"
                >
                  <option value="">-- Pilih Meja --</option>
                  {tables
                    .filter((t) => t.status !== 'MAINTENANCE')
                    .map((t) => (
                      <option key={t.id} value={t.id}>
                        {t.code} — {t.name} ({t.status})
                      </option>
                    ))}
                </select>
              )}

              <input
                type="text"
                value={customerName}
                onChange={(e) => setCustomerName(e.target.value)}
                placeholder="Nama pelanggan (opsional)"
                className="mt-2 h-9 w-full rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-3 text-xs"
              />

              {/* Cart Items */}
              <div className="mt-3 flex-1 space-y-2 overflow-y-auto">
                {items.length === 0 ? (
                  <p className="py-6 text-center text-xs text-[#756458]">
                    Ketuk menu di sebelah kiri untuk menambahkan.
                  </p>
                ) : (
                  items.map((it) => {
                    const unit =
                      it.menu.base_price + it.options.reduce((s, o) => s + o.price_delta, 0);
                    return (
                      <div
                        key={it.key}
                        className="flex items-start justify-between gap-2 rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] p-2.5 text-xs"
                      >
                        <div className="min-w-0 flex-1">
                          <p className="font-bold text-[#2C1E16]">{it.menu.name}</p>
                          {it.options.length > 0 && (
                            <p className="text-[11px] text-[#756458]">
                              {it.options.map((o) => o.name).join(', ')}
                            </p>
                          )}
                          <p className="font-num mt-0.5 font-semibold text-[#5C3D2E]">
                            {formatRupiah(unit * it.quantity)}
                          </p>
                        </div>
                        <div className="flex items-center gap-1">
                          <button
                            type="button"
                            onClick={() =>
                              setItems((prev) =>
                                prev
                                  .map((p) =>
                                    p.key === it.key ? { ...p, quantity: p.quantity - 1 } : p,
                                  )
                                  .filter((p) => p.quantity > 0),
                              )
                            }
                            className="flex h-7 w-7 items-center justify-center rounded-md border border-[#D8C9B6]"
                          >
                            {it.quantity === 1 ? (
                              <Trash2 className="h-3 w-3 text-[#B42318]" />
                            ) : (
                              <Minus className="h-3 w-3" />
                            )}
                          </button>
                          <span className="font-num w-5 text-center font-bold">{it.quantity}</span>
                          <button
                            type="button"
                            onClick={() =>
                              setItems((prev) =>
                                prev.map((p) =>
                                  p.key === it.key ? { ...p, quantity: p.quantity + 1 } : p,
                                ),
                              )
                            }
                            className="flex h-7 w-7 items-center justify-center rounded-md border border-[#D8C9B6]"
                          >
                            <Plus className="h-3 w-3" />
                          </button>
                        </div>
                      </div>
                    );
                  })
                )}
              </div>

              {/* Payment Controls */}
              <div className="mt-3 space-y-2 border-t border-[#E4D8C8] pt-3">
                <div className="grid grid-cols-2 gap-1.5">
                  <button
                    type="button"
                    onClick={() => setPaymentMethod('CASH')}
                    className={`h-8 rounded-lg border text-xs font-bold ${
                      paymentMethod === 'CASH'
                        ? 'border-[#2E6F4E] bg-[#E6F4EC] text-[#1D5B3E]'
                        : 'border-[#D8C9B6] bg-[#FFFDF9] text-[#5C3D2E]'
                    }`}
                  >
                    Tunai
                  </button>
                  <button
                    type="button"
                    onClick={() => setPaymentMethod('QRIS')}
                    className={`h-8 rounded-lg border text-xs font-bold ${
                      paymentMethod === 'QRIS'
                        ? 'border-[#B8502C] bg-[#FDF2EC] text-[#B8502C]'
                        : 'border-[#D8C9B6] bg-[#FFFDF9] text-[#5C3D2E]'
                    }`}
                  >
                    QRIS
                  </button>
                </div>

                {paymentMethod === 'CASH' && (
                  <div className="space-y-2 rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] p-2.5">
                    <label className="flex items-center gap-2 text-xs font-semibold text-[#2C1E16]">
                      <input
                        type="checkbox"
                        checked={payCashNow}
                        onChange={(e) => {
                          setPayCashNow(e.target.checked);
                          if (e.target.checked && !receivedAmount) {
                            setReceivedAmount(String(subtotal));
                          }
                        }}
                        className="accent-[#2E6F4E]"
                      />
                      Konfirmasi bayar tunai sekarang
                    </label>
                    {payCashNow && (
                      <div className="space-y-1.5">
                        <input
                          type="number"
                          min={0}
                          value={receivedAmount}
                          onChange={(e) => setReceivedAmount(e.target.value)}
                          placeholder="Nominal uang diterima"
                          className="font-num h-9 w-full rounded-lg border border-[#D8C9B6] px-2.5 text-xs font-bold"
                        />
                        <div className="flex gap-1.5">
                          <button
                            type="button"
                            onClick={() => setReceivedAmount(String(subtotal))}
                            className="rounded-md border border-[#D8C9B6] bg-[#FAF7F2] px-2 py-1 text-[11px] font-bold"
                          >
                            Uang Pas
                          </button>
                          {[20000, 50000, 100000].map((v) => (
                            <button
                              key={v}
                              type="button"
                              onClick={() => setReceivedAmount(String(v))}
                              className="font-num rounded-md border border-[#D8C9B6] bg-[#FAF7F2] px-2 py-1 text-[11px] font-bold"
                            >
                              {v / 1000}rb
                            </button>
                          ))}
                        </div>
                        {Number(receivedAmount) >= subtotal && subtotal > 0 && (
                          <p className="font-num text-[11px] font-bold text-[#1D5B3E]">
                            Kembalian: {formatRupiah(Number(receivedAmount) - subtotal)}
                          </p>
                        )}
                      </div>
                    )}
                  </div>
                )}

                {errorMsg && (
                  <p className="rounded-lg border border-[#FCA5A5] bg-[#FEE2E2] px-2.5 py-1.5 text-xs font-medium text-[#991B1B]">
                    {errorMsg}
                  </p>
                )}

                <button
                  type="button"
                  disabled={items.length === 0 || submitting}
                  onClick={handleSubmit}
                  className="h-11 w-full rounded-xl bg-[#B8502C] text-xs font-bold text-white transition-colors hover:bg-[#9A3F20] disabled:opacity-50"
                >
                  {submitting
                    ? 'Menyimpan...'
                    : `Buat Pesanan • ${formatRupiah(subtotal)}`}
                </button>
              </div>
            </div>
          </div>
        </div>
      </dialog>

      <ModifierSheet
        menu={activeMenu}
        onClose={() => setActiveMenu(null)}
        onConfirm={(m, qty, opts, note) => addItem(m, qty, opts, note)}
      />
    </>
  );
}
