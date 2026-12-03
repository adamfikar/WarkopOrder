import { useEffect, useRef, useState } from 'react';
import { Banknote, Loader2, Minus, Plus, QrCode, ShoppingBag, Trash2, UtensilsCrossed, X } from 'lucide-react';
import type { OrderView, StoreSettings, TableInfo } from '@/shared/types/api';
import { apiRequest, ApiError } from '@/shared/api/client';
import { formatRupiah, generateIdempotencyKey } from '@/shared/utils/format';
import { calcCartItemUnitPrice, calcCartSubtotal, useCartStore } from './cartStore';

interface CartCheckoutSheetProps {
  open: boolean;
  onClose: () => void;
  table: TableInfo;
  store: StoreSettings;
  onOrderCreated: (order: OrderView) => void;
}

export function CartCheckoutSheet({
  open,
  onClose,
  table,
  store,
  onOrderCreated,
}: CartCheckoutSheetProps) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const {
    qrToken,
    items,
    orderType,
    paymentMethod,
    customerName,
    customerNote,
    setOrderType,
    setPaymentMethod,
    setCustomerName,
    setCustomerNote,
    updateQty,
    clearCart,
  } = useCartStore();

  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  // Keep a stable idempotency key per checkout attempt so retries never duplicate orders
  const idemKeyRef = useRef<string>(generateIdempotencyKey());

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (open) {
      setErrorMsg('');
      idemKeyRef.current = generateIdempotencyKey();
      if (!dialog.open) dialog.showModal();
    } else if (dialog.open) {
      dialog.close();
    }
  }, [open]);

  const subtotal = calcCartSubtotal(items);
  const serviceEst = Math.round(subtotal * (store.service_charge_percent / 100));
  const taxEst = Math.round((subtotal + serviceEst) * (store.tax_rate_percent / 100));
  const packagingEst = orderType === 'TAKEAWAY' ? store.packaging_fee_amount : 0;
  const totalEst = subtotal + serviceEst + taxEst + packagingEst;

  async function handleCheckout() {
    if (items.length === 0 || submitting) return;
    setSubmitting(true);
    setErrorMsg('');

    try {
      const order = await apiRequest<OrderView>('/api/v1/public/orders', {
        method: 'POST',
        idempotencyKey: idemKeyRef.current,
        body: JSON.stringify({
          qr_token: qrToken,
          order_type: orderType,
          payment_method: paymentMethod,
          customer_name: customerName.trim(),
          customer_note: customerNote.trim(),
          items: items.map((it) => ({
            menu_id: it.menu.id,
            quantity: it.quantity,
            modifier_option_ids: it.selectedOptions.map((o) => o.id),
            item_note: it.itemNote,
          })),
        }),
      });
      clearCart();
      onClose();
      onOrderCreated(order);
    } catch (err) {
      if (err instanceof ApiError) {
        setErrorMsg(err.message);
      } else {
        setErrorMsg('Gagal mengirim pesanan. Periksa koneksi internet dan coba lagi.');
      }
      // Only generate a fresh idempotency key if server rejected validation (4xx)
      if (err instanceof ApiError && err.status >= 400 && err.status < 500) {
        idemKeyRef.current = generateIdempotencyKey();
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <dialog
      ref={dialogRef}
      className="warkop-sheet"
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === dialogRef.current) onClose();
      }}
    >
      <div className="flex max-h-[90vh] flex-col rounded-t-2xl border border-[#E4D8C8] bg-[#FFFDF9] sm:rounded-2xl">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-[#E4D8C8] px-5 py-4">
          <div>
            <h2 className="text-base font-bold text-[#2C1E16]">Ringkasan Pesanan</h2>
            <p className="text-xs text-[#756458]">{table.name}</p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup keranjang"
            className="flex h-9 w-9 items-center justify-center rounded-full border border-[#E4D8C8] bg-[#FAF7F2] text-[#5C3D2E]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
          {/* Dine-in vs Takeaway */}
          <div className="grid grid-cols-2 gap-2 rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-1">
            <button
              type="button"
              onClick={() => setOrderType('DINE_IN')}
              className={`flex h-10 items-center justify-center gap-2 rounded-lg text-xs font-bold transition-colors ${
                orderType === 'DINE_IN'
                  ? 'bg-[#2C1E16] text-white'
                  : 'text-[#5C3D2E] hover:bg-[#F1E8DC]'
              }`}
            >
              <UtensilsCrossed className="h-3.5 w-3.5" />
              Makan di Tempat
            </button>
            <button
              type="button"
              onClick={() => setOrderType('TAKEAWAY')}
              className={`flex h-10 items-center justify-center gap-2 rounded-lg text-xs font-bold transition-colors ${
                orderType === 'TAKEAWAY'
                  ? 'bg-[#2C1E16] text-white'
                  : 'text-[#5C3D2E] hover:bg-[#F1E8DC]'
              }`}
            >
              <ShoppingBag className="h-3.5 w-3.5" />
              Bungkus (Takeaway)
            </button>
          </div>

          {/* Items list */}
          {items.length === 0 ? (
            <p className="py-6 text-center text-sm text-[#756458]">Keranjang masih kosong.</p>
          ) : (
            <ul className="divide-y divide-[#EFE7DC] rounded-xl border border-[#E4D8C8] bg-[#FAF7F2]/50">
              {items.map((item) => {
                const unit = calcCartItemUnitPrice(item);
                return (
                  <li key={item.key} className="flex items-start justify-between gap-3 p-3.5">
                    <div className="min-w-0 flex-1">
                      <p className="text-sm font-bold text-[#2C1E16]">{item.menu.name}</p>
                      {item.selectedOptions.length > 0 && (
                        <p className="mt-0.5 text-xs text-[#756458]">
                          {item.selectedOptions.map((o) => o.name).join(', ')}
                        </p>
                      )}
                      {item.itemNote && (
                        <p className="mt-0.5 text-xs italic text-[#8B6F5C]">"{item.itemNote}"</p>
                      )}
                      <p className="font-num mt-1 text-xs font-semibold text-[#5C3D2E]">
                        {formatRupiah(unit * item.quantity)}
                      </p>
                    </div>

                    <div className="flex items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => updateQty(item.key, -1)}
                        aria-label="Kurangi"
                        className="flex h-8 w-8 items-center justify-center rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] text-[#5C3D2E]"
                      >
                        {item.quantity === 1 ? (
                          <Trash2 className="h-3.5 w-3.5 text-[#B42318]" />
                        ) : (
                          <Minus className="h-3.5 w-3.5" />
                        )}
                      </button>
                      <span className="font-num w-6 text-center text-xs font-bold">
                        {item.quantity}
                      </span>
                      <button
                        type="button"
                        onClick={() => updateQty(item.key, 1)}
                        aria-label="Tambah"
                        className="flex h-8 w-8 items-center justify-center rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] text-[#5C3D2E]"
                      >
                        <Plus className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </li>
                );
              })}
            </ul>
          )}

          {/* Customer Info */}
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="cust-name" className="mb-1 block text-xs font-bold text-[#2C1E16]">
                Nama Pemesan <span className="font-normal text-[#756458]">(opsional)</span>
              </label>
              <input
                id="cust-name"
                type="text"
                maxLength={80}
                value={customerName}
                onChange={(e) => setCustomerName(e.target.value)}
                placeholder="Mis. Andi"
                className="w-full rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-3 py-2 text-sm focus:border-[#5C3D2E] focus:outline-none"
              />
            </div>
            <div>
              <label htmlFor="cust-note" className="mb-1 block text-xs font-bold text-[#2C1E16]">
                Catatan Umum <span className="font-normal text-[#756458]">(opsional)</span>
              </label>
              <input
                id="cust-note"
                type="text"
                maxLength={200}
                value={customerNote}
                onChange={(e) => setCustomerNote(e.target.value)}
                placeholder="Mis. diantar barengan"
                className="w-full rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-3 py-2 text-sm focus:border-[#5C3D2E] focus:outline-none"
              />
            </div>
          </div>

          {/* Payment Method */}
          <div className="space-y-2">
            <p className="text-xs font-bold uppercase tracking-wider text-[#756458]">
              Metode Pembayaran
            </p>
            <div className="grid grid-cols-2 gap-2.5">
              <button
                type="button"
                onClick={() => setPaymentMethod('QRIS')}
                className={`flex flex-col items-start gap-1 rounded-xl border p-3 text-left transition-colors ${
                  paymentMethod === 'QRIS'
                    ? 'border-[#B8502C] bg-[#FDF2EC]'
                    : 'border-[#E4D8C8] bg-[#FAF7F2] hover:bg-[#F1E8DC]'
                }`}
              >
                <QrCode className="h-4 w-4 text-[#B8502C]" />
                <span className="text-sm font-bold text-[#2C1E16]">QRIS Dinamis</span>
                <span className="text-[11px] text-[#756458]">Scan langsung dari HP</span>
              </button>
              <button
                type="button"
                onClick={() => setPaymentMethod('CASH')}
                className={`flex flex-col items-start gap-1 rounded-xl border p-3 text-left transition-colors ${
                  paymentMethod === 'CASH'
                    ? 'border-[#B8502C] bg-[#FDF2EC]'
                    : 'border-[#E4D8C8] bg-[#FAF7F2] hover:bg-[#F1E8DC]'
                }`}
              >
                <Banknote className="h-4 w-4 text-[#2E6F4E]" />
                <span className="text-sm font-bold text-[#2C1E16]">Tunai di Kasir</span>
                <span className="text-[11px] text-[#756458]">Bayar langsung ke kasir</span>
              </button>
            </div>
          </div>

          {/* Receipt Breakdown */}
          <div className="rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-4 text-sm">
            <div className="flex justify-between text-[#5C3D2E]">
              <span>Subtotal</span>
              <span className="font-num font-medium">{formatRupiah(subtotal)}</span>
            </div>
            {serviceEst > 0 && (
              <div className="mt-1.5 flex justify-between text-[#5C3D2E]">
                <span>Service Charge ({store.service_charge_percent}%)</span>
                <span className="font-num font-medium">{formatRupiah(serviceEst)}</span>
              </div>
            )}
            {taxEst > 0 && (
              <div className="mt-1.5 flex justify-between text-[#5C3D2E]">
                <span>Pajak ({store.tax_rate_percent}%)</span>
                <span className="font-num font-medium">{formatRupiah(taxEst)}</span>
              </div>
            )}
            {packagingEst > 0 && (
              <div className="mt-1.5 flex justify-between text-[#5C3D2E]">
                <span>Biaya Kemasan</span>
                <span className="font-num font-medium">{formatRupiah(packagingEst)}</span>
              </div>
            )}
            <div className="receipt-divider my-3" />
            <div className="flex justify-between text-base font-extrabold text-[#2C1E16]">
              <span>Estimasi Total</span>
              <span className="font-num">{formatRupiah(totalEst)}</span>
            </div>
            <p className="mt-1.5 text-[11px] text-[#756458]">
              Total final divalidasi ulang oleh server saat pesanan dibuat.
            </p>
          </div>
        </div>

        {/* Footer CTA */}
        <div className="border-t border-[#E4D8C8] bg-[#FAF7F2] px-5 py-3.5">
          {errorMsg && (
            <p
              role="alert"
              className="mb-2.5 rounded-xl border border-[#FCA5A5] bg-[#FEE2E2] px-3.5 py-2.5 text-xs font-medium text-[#991B1B]"
            >
              {errorMsg}
            </p>
          )}
          <button
            type="button"
            disabled={items.length === 0 || submitting}
            onClick={handleCheckout}
            className="flex h-12 w-full cursor-pointer items-center justify-center gap-2 rounded-xl bg-[#B8502C] text-sm font-bold text-white transition-colors hover:bg-[#9A3F20] disabled:cursor-not-allowed disabled:opacity-60"
          >
            {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
            {submitting ? 'Memproses Pesanan...' : `Pesan Sekarang • ${formatRupiah(totalEst)}`}
          </button>
        </div>
      </div>
    </dialog>
  );
}
