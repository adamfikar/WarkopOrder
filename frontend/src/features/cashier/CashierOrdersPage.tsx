import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Calendar, CheckCircle2, ChevronLeft, ChevronRight, Plus, Printer, Receipt, XCircle } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { PaginatedOrdersResponse, StaffPrincipal, StoreSettings, TableInfo } from '@/shared/types/api';
import {
  formatRupiah,
  formatTimeWIB,
  getTodayWIBDateString,
  ITEM_STATUS_LABEL,
  ORDER_STATUS_META,
  PAYMENT_STATUS_META,
} from '@/shared/utils/format';
import { StaffShell } from '@/shared/ui/StaffShell';
import { WalkInOrderModal } from './WalkInOrderModal';
import { OrderPaymentPanel } from './OrderPaymentPanel';
import { printThermalReceipt } from './printThermalReceipt';

type FilterTab = 'ALL' | 'UNPAID' | 'ACTIVE_KITCHEN' | 'READY' | 'DONE';

export function CashierOrdersPage() {
  return <StaffShell allowedRoles={['CASHIER', 'OWNER']}>{(user) => <CashierContent user={user} />}</StaffShell>;
}

function CashierContent({ user }: { user: StaffPrincipal }) {
  const queryClient = useQueryClient();
  const [selectedDate, setSelectedDate] = useState<string>(() => getTodayWIBDateString());
  const [filter, setFilter] = useState<FilterTab>('ALL');
  const [page, setPage] = useState(1);
  const [selectedId, setSelectedId] = useState<string>('');
  const [walkInOpen, setWalkInOpen] = useState(false);

  const [cancelReason, setCancelReason] = useState('');
  const [showCancelForm, setShowCancelForm] = useState(false);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const ordersQuery = useQuery({
    queryKey: ['staff-orders', selectedDate, filter, page],
    queryFn: () =>
      apiRequest<PaginatedOrdersResponse>(
        `/api/v1/orders?date=${encodeURIComponent(selectedDate)}&status_group=${filter}&page=${page}&limit=8`,
      ),
    refetchInterval: 10000,
  });

  const tablesQuery = useQuery({
    queryKey: ['staff-tables'],
    queryFn: () => apiRequest<TableInfo[]>('/api/v1/tables'),
    refetchInterval: 15000,
  });

  const storeQuery = useQuery({
    queryKey: ['public-store'],
    queryFn: () => apiRequest<StoreSettings>('/api/v1/public/store'),
    staleTime: 60_000,
  });

  const filteredOrders = ordersQuery.data?.items ?? [];
  const totalOrders = ordersQuery.data?.total ?? 0;
  const totalPages = ordersQuery.data?.total_pages ?? 1;

  const selectedOrder =
    filteredOrders.find((o) => o.id === selectedId) ?? filteredOrders[0] ?? null;

  const serveItemMut = useMutation({
    mutationFn: (itemId: string) =>
      apiRequest(`/api/v1/kitchen/items/${itemId}/status`, {
        method: 'PATCH',
        body: JSON.stringify({ status: 'SERVED' }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Item ditandai sudah disajikan (SERVED).' });
      queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
      queryClient.invalidateQueries({ queryKey: ['kitchen-queue'] });
    },
    onError: (err) => {
      setFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal memperbarui status item.',
      });
    },
  });

  const cancelMut = useMutation({
    mutationFn: ({ orderId, reason }: { orderId: string; reason: string }) =>
      apiRequest(`/api/v1/orders/${orderId}/cancel`, {
        method: 'POST',
        body: JSON.stringify({ reason }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Pesanan berhasil dibatalkan dan dicatat di audit log.' });
      setCancelReason('');
      setShowCancelForm(false);
      queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
      queryClient.invalidateQueries({ queryKey: ['kitchen-queue'] });
    },
    onError: (err) => {
      setFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal membatalkan pesanan.',
      });
    },
  });

  return (
    <main className="mx-auto max-w-7xl px-4 py-5 sm:px-6">
      {/* Top Action Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-1.5">
          <label className="inline-flex h-9 items-center gap-1.5 rounded-full border border-[#D8C9B6] bg-[#FFFDF9] px-3 text-xs font-bold text-[#2C1E16]">
            <Calendar className="h-3.5 w-3.5 text-[#B8502C]" />
            <input
              type="date"
              value={selectedDate}
              onChange={(e) => {
                setSelectedDate(e.target.value || getTodayWIBDateString());
                setPage(1);
              }}
              className="font-num bg-transparent text-xs font-bold focus:outline-none"
            />
          </label>
          {(
            [
              ['ALL', 'Semua'],
              ['UNPAID', 'Belum Lunas'],
              ['ACTIVE_KITCHEN', 'Di Dapur'],
              ['READY', 'Siap Saji'],
              ['DONE', 'Selesai / Batal'],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => {
                setFilter(key);
                setPage(1);
              }}
              className={`cursor-pointer rounded-full border px-3 py-1.5 text-xs font-bold transition-colors ${
                filter === key
                  ? 'border-[#2C1E16] bg-[#2C1E16] text-white'
                  : 'border-[#D8C9B6] bg-[#FFFDF9] text-[#5C3D2E] hover:bg-[#F1E8DC]'
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        <button
          type="button"
          onClick={() => setWalkInOpen(true)}
          className="inline-flex h-10 items-center gap-2 rounded-xl bg-[#B8502C] px-4 text-xs font-bold text-white transition-colors hover:bg-[#9A3F20]"
        >
          <Plus className="h-4 w-4" />
          Walk-in Order
        </button>
      </div>

      {feedback && (
        <div
          role="status"
          className={`mt-4 flex items-center justify-between rounded-xl border px-4 py-2.5 text-xs font-semibold ${
            feedback.type === 'ok'
              ? 'border-[#A7D7BC] bg-[#E6F4EC] text-[#1D5B3E]'
              : 'border-[#FCA5A5] bg-[#FEE2E2] text-[#991B1B]'
          }`}
        >
          <span>{feedback.text}</span>
          <button type="button" onClick={() => setFeedback(null)} className="ml-3 underline">
            Tutup
          </button>
        </div>
      )}

      {/* Split View */}
      <div className="mt-4 grid gap-4 lg:grid-cols-12">
        {/* Left: Order List */}
        <section className="space-y-2.5 lg:col-span-5">
          {filteredOrders.length === 0 ? (
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-10 text-center">
              <Receipt className="mx-auto h-7 w-7 text-[#A39386]" />
              <p className="mt-2 text-sm font-semibold text-[#5C3D2E]">Tidak ada pesanan di filter ini.</p>
            </div>
          ) : (
            filteredOrders.map((ord) => {
              const isSelected = selectedOrder?.id === ord.id;
              const st = ORDER_STATUS_META[ord.status] ?? ORDER_STATUS_META.NEW;
              const pay = PAYMENT_STATUS_META[ord.payment_status] ?? PAYMENT_STATUS_META.UNPAID;
              return (
                <button
                  key={ord.id}
                  type="button"
                  onClick={() => {
                    setSelectedId(ord.id);
                    setShowCancelForm(false);
                    setFeedback(null);
                  }}
                  className={`w-full rounded-2xl border p-4 text-left transition-colors ${
                    isSelected
                      ? 'border-[#2C1E16] bg-[#FFFDF9] ring-1 ring-[#2C1E16]'
                      : 'border-[#E4D8C8] bg-[#FFFDF9] hover:border-[#C8B59E]'
                  }`}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <p className="font-num text-sm font-extrabold text-[#2C1E16]">
                        {ord.order_number}
                      </p>
                      <p className="mt-0.5 text-xs text-[#756458]">
                        {ord.table_name || 'Takeaway'} • {formatTimeWIB(ord.created_at)} WIB
                      </p>
                    </div>
                    <span className="font-num text-sm font-bold text-[#2C1E16]">
                      {formatRupiah(ord.total_amount)}
                    </span>
                  </div>
                  <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
                    <span className={`rounded-full border px-2 py-0.5 text-[10px] font-bold ${st.badgeClass}`}>
                      {st.label}
                    </span>
                    <span className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${pay.badgeClass}`}>
                      {ord.payment_method} • {pay.label}
                    </span>
                    <span className="ml-auto text-[11px] text-[#756458]">
                      {ord.items.length} item
                    </span>
                  </div>
                </button>
              );
            })
          )}

          {/* Pagination Footer */}
          {totalOrders > 0 && (
            <div className="flex items-center justify-between rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] px-3.5 py-2.5 text-xs">
              <span className="font-num text-[#756458]">
                Hal <strong className="text-[#2C1E16]">{page}</strong>/{totalPages} • {totalOrders}{' '}
                order
              </span>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={page <= 1}
                  onClick={() => setPage((p) => Math.max(1, p - 1))}
                  className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-2.5 font-bold text-[#2C1E16] disabled:cursor-not-allowed disabled:opacity-40"
                >
                  <ChevronLeft className="h-3.5 w-3.5" />
                  Prev
                </button>
                <button
                  type="button"
                  disabled={page >= totalPages}
                  onClick={() => setPage((p) => Math.min(totalPages, p + 1))}
                  className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-2.5 font-bold text-[#2C1E16] disabled:cursor-not-allowed disabled:opacity-40"
                >
                  Next
                  <ChevronRight className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          )}
        </section>

        {/* Right: Order Detail & Actions */}
        <section className="lg:col-span-7">
          {!selectedOrder ? (
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-12 text-center text-sm text-[#756458]">
              Pilih pesanan di sebelah kiri untuk melihat detail & aksi kasir.
            </div>
          ) : (
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5">
              <div className="flex flex-wrap items-start justify-between gap-3 border-b border-[#EFE7DC] pb-4">
                <div>
                  <p className="text-[11px] font-bold uppercase tracking-wider text-[#756458]">
                    {selectedOrder.source === 'CASHIER_WALK_IN' ? 'Walk-in Kasir' : 'Customer QR'}
                  </p>
                  <h2 className="font-num text-xl font-extrabold text-[#2C1E16]">
                    {selectedOrder.order_number}
                  </h2>
                  <p className="mt-0.5 text-xs text-[#5C3D2E]">
                    {selectedOrder.table_name || 'Bungkus (Takeaway)'}
                    {selectedOrder.customer_name ? ` • ${selectedOrder.customer_name}` : ''} •{' '}
                    {formatTimeWIB(selectedOrder.created_at)} WIB
                  </p>
                </div>
                <div className="flex flex-col items-end gap-1.5">
                  <div className="flex items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => printThermalReceipt(selectedOrder, storeQuery.data, '58mm')}
                      className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-2.5 text-[11px] font-bold text-[#2C1E16] hover:bg-[#F1E8DC]"
                      title="Cetak struk ukuran thermal 58mm"
                    >
                      <Printer className="h-3.5 w-3.5 text-[#B8502C]" />
                      Struk 58mm
                    </button>
                    <button
                      type="button"
                      onClick={() => printThermalReceipt(selectedOrder, storeQuery.data, '80mm')}
                      className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-2 text-[11px] font-bold text-[#5C3D2E] hover:bg-[#F1E8DC]"
                      title="Cetak struk ukuran thermal 80mm"
                    >
                      80mm
                    </button>
                  </div>
                  <span
                    className={`rounded-full border px-2.5 py-0.5 text-xs font-bold ${
                      (ORDER_STATUS_META[selectedOrder.status] ?? ORDER_STATUS_META.NEW).badgeClass
                    }`}
                  >
                    {(ORDER_STATUS_META[selectedOrder.status] ?? ORDER_STATUS_META.NEW).label}
                  </span>
                  <span
                    className={`rounded-full border px-2.5 py-0.5 text-xs font-semibold ${
                      (PAYMENT_STATUS_META[selectedOrder.payment_status] ?? PAYMENT_STATUS_META.UNPAID)
                        .badgeClass
                    }`}
                  >
                    {selectedOrder.payment_method} •{' '}
                    {(PAYMENT_STATUS_META[selectedOrder.payment_status] ?? PAYMENT_STATUS_META.UNPAID).label}
                  </span>
                </div>
              </div>

              {/* Items with per-item SERVED action */}
              <ul className="mt-4 divide-y divide-[#EFE7DC]">
                {selectedOrder.items.map((it) => (
                  <li key={it.id} className="flex items-start justify-between gap-3 py-3">
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span className="font-num text-sm font-bold text-[#B8502C]">
                          {it.quantity}x
                        </span>
                        <span className="text-sm font-bold text-[#2C1E16]">{it.menu_name}</span>
                        <span className="rounded bg-[#F1E8DC] px-1.5 py-0.5 text-[10px] font-bold text-[#5C3D2E]">
                          {ITEM_STATUS_LABEL[it.status] ?? it.status}
                        </span>
                      </div>
                      {it.modifiers.length > 0 && (
                        <p className="mt-0.5 text-xs text-[#756458]">
                          {it.modifiers.map((m) => m.option_name).join(', ')}
                        </p>
                      )}
                      {it.item_note && (
                        <p className="mt-0.5 text-xs italic text-[#8B6F5C]">"{it.item_note}"</p>
                      )}
                    </div>
                    <div className="flex items-center gap-2.5">
                      {it.status === 'READY' && (
                        <button
                          type="button"
                          disabled={serveItemMut.isPending}
                          onClick={() => serveItemMut.mutate(it.id)}
                          className="inline-flex items-center gap-1 rounded-lg bg-[#2E6F4E] px-2.5 py-1.5 text-[11px] font-bold text-white hover:bg-[#23573C]"
                        >
                          <CheckCircle2 className="h-3.5 w-3.5" />
                          Sajikan
                        </button>
                      )}
                      <span className="font-num text-sm font-semibold text-[#2C1E16]">
                        {formatRupiah(it.final_amount)}
                      </span>
                    </div>
                  </li>
                ))}
              </ul>

              <div className="receipt-divider my-3" />
              <div className="flex justify-between text-base font-extrabold text-[#2C1E16]">
                <span>Total Tagihan</span>
                <span className="font-num">{formatRupiah(selectedOrder.total_amount)}</span>
              </div>

              {/* Phase 3 Payment Panel: Split Cash, Duitku QRIS, Sandbox Simulator & Refund */}
              <OrderPaymentPanel order={selectedOrder} onFeedback={setFeedback} />

              {/* Cancel Order Section */}
              {selectedOrder.status !== 'SERVED' && selectedOrder.status !== 'CANCELLED' && (
                <div className="mt-4 border-t border-[#EFE7DC] pt-4">
                  {!showCancelForm ? (
                    <button
                      type="button"
                      onClick={() => setShowCancelForm(true)}
                      className="inline-flex items-center gap-1.5 text-xs font-bold text-[#B42318] hover:underline"
                    >
                      <XCircle className="h-3.5 w-3.5" />
                      Batalkan Pesanan
                    </button>
                  ) : (
                    <div className="space-y-2 rounded-xl border border-[#FCA5A5] bg-[#FEF2F2] p-3.5">
                      <p className="text-xs font-bold text-[#991B1B]">
                        Alasan Pembatalan {user.role_code !== 'OWNER' && '(Item COOKING butuh Owner)'}
                      </p>
                      <input
                        type="text"
                        value={cancelReason}
                        onChange={(e) => setCancelReason(e.target.value)}
                        placeholder="Contoh: Pelanggan ganti menu / salah pesan"
                        className="h-9 w-full rounded-lg border border-[#FCA5A5] bg-white px-3 text-xs"
                      />
                      <div className="flex gap-2">
                        <button
                          type="button"
                          disabled={cancelReason.trim().length < 3 || cancelMut.isPending}
                          onClick={() =>
                            cancelMut.mutate({ orderId: selectedOrder.id, reason: cancelReason })
                          }
                          className="h-9 rounded-lg bg-[#B42318] px-3.5 text-xs font-bold text-white disabled:opacity-50"
                        >
                          Konfirmasi Batal
                        </button>
                        <button
                          type="button"
                          onClick={() => setShowCancelForm(false)}
                          className="h-9 rounded-lg border border-[#D8C9B6] bg-white px-3 text-xs font-semibold text-[#5C3D2E]"
                        >
                          Batal
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>
          )}
        </section>
      </div>

      <WalkInOrderModal
        open={walkInOpen}
        onClose={() => setWalkInOpen(false)}
        tables={tablesQuery.data ?? []}
        onCreated={(ord) => {
          setSelectedId(ord.id);
          setFeedback({ type: 'ok', text: `Pesanan walk-in ${ord.order_number} berhasil dibuat.` });
        }}
      />
    </main>
  );
}
