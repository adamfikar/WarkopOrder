import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowRightLeft, CheckCircle2, DoorClosed, Receipt, Sparkles, Wrench } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { PaginatedOrdersResponse, StaffPrincipal, TableInfo } from '@/shared/types/api';
import {
  formatRupiah,
  formatTimeWIB,
  ORDER_STATUS_META,
  PAYMENT_STATUS_META,
  TABLE_STATUS_LABEL,
} from '@/shared/utils/format';
import { StaffShell } from '@/shared/ui/StaffShell';

interface TableOverview extends TableInfo {
  session_opened_at?: string;
  active_orders: number;
}

const STATUS_STYLE: Record<string, { label: string; card: string; pill: string }> = {
  AVAILABLE: {
    label: 'Kosong',
    card: 'border-[#E4D8C8] bg-[#FFFDF9]',
    pill: 'bg-[#E6F4EC] text-[#1D5B3E]',
  },
  OCCUPIED: {
    label: 'Terisi',
    card: 'border-[#D9A78B] bg-[#FDF2EC]',
    pill: 'bg-[#B8502C] text-white',
  },
  NEEDS_CLEANING: {
    label: 'Perlu Dibersihkan',
    card: 'border-[#F5D08A] bg-[#FEF9EB]',
    pill: 'bg-[#FEF3C7] text-[#92400E]',
  },
  MAINTENANCE: {
    label: 'Perbaikan',
    card: 'border-[#D1D5DB] bg-[#F3F4F6]',
    pill: 'bg-[#4B5563] text-white',
  },
};

export function TablesManagementPage() {
  return <StaffShell allowedRoles={['CASHIER', 'OWNER']}>{(user) => <TablesContent user={user} />}</StaffShell>;
}

function TablesContent({ user }: { user: StaffPrincipal }) {
  const queryClient = useQueryClient();
  const [selectedTable, setSelectedTable] = useState<TableOverview | null>(null);
  const [targetTableId, setTargetTableId] = useState('');
  const [reason, setReason] = useState('');
  const [forceClose, setForceClose] = useState(false);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const tablesQuery = useQuery({
    queryKey: ['staff-tables'],
    queryFn: () => apiRequest<TableOverview[]>('/api/v1/tables'),
    refetchInterval: 10000,
  });

  const tables = tablesQuery.data ?? [];
  const availableTables = tables.filter((t) => t.status === 'AVAILABLE');
  const activeTable = tables.find((t) => t.id === selectedTable?.id) ?? null;

  const sessionOrdersQuery = useQuery({
    queryKey: ['table-session-orders', activeTable?.active_session_id],
    queryFn: () =>
      apiRequest<PaginatedOrdersResponse>(
        `/api/v1/orders?table_session_id=${encodeURIComponent(activeTable!.active_session_id!)}&limit=30`,
      ),
    enabled: Boolean(activeTable?.status === 'OCCUPIED' && activeTable?.active_session_id),
    refetchInterval: 10000,
  });

  const sessionOrders = sessionOrdersQuery.data?.items ?? [];
  const sessionTotal = sessionOrders
    .filter((o) => o.status !== 'CANCELLED')
    .reduce((sum, o) => sum + o.total_amount, 0);

  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ['staff-tables'] });
    queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
  };

  const statusMut = useMutation({
    mutationFn: ({ id, status }: { id: string; status: string }) =>
      apiRequest(`/api/v1/tables/${id}/status`, {
        method: 'PATCH',
        body: JSON.stringify({ status, reason: '' }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Status meja berhasil diperbarui.' });
      refresh();
    },
    onError: (err) =>
      setFeedback({ type: 'err', text: err instanceof ApiError ? err.message : 'Gagal ubah status.' }),
  });

  const closeMut = useMutation({
    mutationFn: ({ id, force, reasonText }: { id: string; force: boolean; reasonText: string }) =>
      apiRequest(`/api/v1/tables/${id}/close-session`, {
        method: 'POST',
        body: JSON.stringify({ force, reason: reasonText }),
      }),
    onSuccess: () => {
      setFeedback({
        type: 'ok',
        text: 'Sesi meja ditutup. Status meja berubah menjadi Perlu Dibersihkan.',
      });
      setReason('');
      setForceClose(false);
      refresh();
    },
    onError: (err) =>
      setFeedback({ type: 'err', text: err instanceof ApiError ? err.message : 'Gagal menutup sesi.' }),
  });

  const moveMut = useMutation({
    mutationFn: ({ id, targetId, reasonText }: { id: string; targetId: string; reasonText: string }) =>
      apiRequest(`/api/v1/tables/${id}/move-session`, {
        method: 'POST',
        body: JSON.stringify({ target_table_id: targetId, reason: reasonText }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Sesi meja dan seluruh pesanan berhasil dipindahkan.' });
      setTargetTableId('');
      setReason('');
      refresh();
    },
    onError: (err) =>
      setFeedback({ type: 'err', text: err instanceof ApiError ? err.message : 'Gagal pindah meja.' }),
  });

  return (
    <main className="mx-auto max-w-7xl px-4 py-5 sm:px-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-lg font-extrabold tracking-tight text-[#2C1E16]">Manajemen Meja</h1>
          <p className="text-xs text-[#756458]">
            Kelola status meja, pindah meja, dan penutupan sesi kunjungan.
          </p>
        </div>
        <div className="flex gap-2 text-[11px] font-bold">
          <span className="rounded-full bg-[#E6F4EC] px-2.5 py-1 text-[#1D5B3E]">
            Kosong: {tables.filter((t) => t.status === 'AVAILABLE').length}
          </span>
          <span className="rounded-full bg-[#FDF2EC] px-2.5 py-1 text-[#B8502C]">
            Terisi: {tables.filter((t) => t.status === 'OCCUPIED').length}
          </span>
          <span className="rounded-full bg-[#FEF3C7] px-2.5 py-1 text-[#92400E]">
            Bersihkan: {tables.filter((t) => t.status === 'NEEDS_CLEANING').length}
          </span>
        </div>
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

      <div className="mt-5 grid items-start gap-5 lg:grid-cols-12">
        {/* Table Grid */}
        <section className="grid content-start grid-cols-2 gap-3 sm:grid-cols-4 lg:col-span-8">
          {tables.map((tb) => {
            const st = STATUS_STYLE[tb.status] ?? STATUS_STYLE.AVAILABLE;
            const selected = activeTable?.id === tb.id;
            return (
              <button
                key={tb.id}
                type="button"
                onClick={() => {
                  setSelectedTable(tb);
                  setTargetTableId('');
                  setReason('');
                  setForceClose(false);
                }}
                className={`flex flex-col justify-between rounded-2xl border p-4 text-left transition-all ${st.card} ${
                  selected ? 'ring-2 ring-[#2C1E16]' : 'hover:border-[#B8A590]'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-num text-base font-extrabold text-[#2C1E16]">{tb.code}</span>
                  <span className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${st.pill}`}>
                    {st.label}
                  </span>
                </div>
                <p className="mt-1.5 text-xs font-semibold text-[#5C3D2E]">{tb.name}</p>
                <div className="mt-3 flex items-center justify-between text-[11px] text-[#756458]">
                  <span>Kap. {tb.capacity}</span>
                  {tb.status === 'OCCUPIED' && (
                    <span className="font-num font-bold text-[#B8502C]">
                      {tb.active_orders} aktif
                    </span>
                  )}
                </div>
              </button>
            );
          })}
        </section>

        {/* Action Panel */}
        <section className="lg:col-span-4">
          {!activeTable ? (
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-8 text-center text-xs text-[#756458]">
              Pilih salah satu meja untuk mengelola status, pindah meja, atau tutup sesi.
            </div>
          ) : (
            <div className="space-y-4 rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5">
              <div className="border-b border-[#EFE7DC] pb-3">
                <p className="font-num text-lg font-extrabold text-[#2C1E16]">
                  {activeTable.code} — {activeTable.name}
                </p>
                <p className="mt-0.5 text-xs text-[#756458]">
                  Status:{' '}
                  <span className="font-bold text-[#2C1E16]">
                    {TABLE_STATUS_LABEL[activeTable.status] ?? activeTable.status}
                  </span>
                  {activeTable.session_opened_at &&
                    ` • Sesi sejak ${formatTimeWIB(activeTable.session_opened_at)} WIB`}
                </p>
              </div>

              {activeTable.status === 'NEEDS_CLEANING' && (
                <button
                  type="button"
                  disabled={statusMut.isPending}
                  onClick={() => statusMut.mutate({ id: activeTable.id, status: 'AVAILABLE' })}
                  className="flex h-11 w-full cursor-pointer items-center justify-center gap-2 rounded-xl bg-[#2E6F4E] text-xs font-bold text-white hover:bg-[#23573C]"
                >
                  <Sparkles className="h-4 w-4" />
                  Tandai Sudah Bersih (Siap Dipakai)
                </button>
              )}

              {activeTable.status === 'AVAILABLE' && (
                <button
                  type="button"
                  disabled={statusMut.isPending}
                  onClick={() => statusMut.mutate({ id: activeTable.id, status: 'MAINTENANCE' })}
                  className="flex h-10 w-full cursor-pointer items-center justify-center gap-2 rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] text-xs font-bold text-[#5C3D2E] hover:bg-[#F1E8DC]"
                >
                  <Wrench className="h-4 w-4" />
                  Tandai Dalam Perbaikan
                </button>
              )}

              {activeTable.status === 'MAINTENANCE' && (
                <button
                  type="button"
                  disabled={statusMut.isPending}
                  onClick={() => statusMut.mutate({ id: activeTable.id, status: 'AVAILABLE' })}
                  className="flex h-10 w-full cursor-pointer items-center justify-center gap-2 rounded-xl bg-[#2E6F4E] text-xs font-bold text-white"
                >
                  <CheckCircle2 className="h-4 w-4" />
                  Aktifkan Kembali (Siap Dipakai)
                </button>
              )}

              {activeTable.status === 'OCCUPIED' && (
                <>
                  {/* Active Table Session Order History */}
                  <div className="space-y-2.5 rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-3.5">
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-1.5 text-xs font-bold text-[#2C1E16]">
                        <Receipt className="h-4 w-4 text-[#B8502C]" />
                        <span>Riwayat Pesanan Sesi Ini ({sessionOrders.length})</span>
                      </div>
                      <span className="font-num text-xs font-extrabold text-[#2C1E16]">
                        {formatRupiah(sessionTotal)}
                      </span>
                    </div>

                    {sessionOrdersQuery.isLoading ? (
                      <p className="py-2 text-[11px] text-[#756458]">Memuat riwayat pesanan...</p>
                    ) : sessionOrders.length === 0 ? (
                      <p className="py-2 text-[11px] text-[#756458]">
                        Belum ada pesanan di sesi meja ini.
                      </p>
                    ) : (
                      <ul className="max-h-56 space-y-2 overflow-y-auto pr-0.5">
                        {sessionOrders.map((ord) => {
                          const st = ORDER_STATUS_META[ord.status] ?? ORDER_STATUS_META.NEW;
                          const pay =
                            PAYMENT_STATUS_META[ord.payment_status] ?? PAYMENT_STATUS_META.UNPAID;
                          return (
                            <li
                              key={ord.id}
                              className="rounded-lg border border-[#E4D8C8] bg-[#FFFDF9] p-2.5 text-[11px]"
                            >
                              <div className="flex items-center justify-between gap-2">
                                <span className="font-num font-bold text-[#2C1E16]">
                                  {ord.order_number}
                                </span>
                                <span className="font-num font-bold text-[#2C1E16]">
                                  {formatRupiah(ord.total_amount)}
                                </span>
                              </div>
                              <p className="mt-0.5 line-clamp-1 text-[#5C3D2E]">
                                {ord.items.map((it) => `${it.quantity}x ${it.menu_name}`).join(', ')}
                              </p>
                              <div className="mt-1.5 flex flex-wrap items-center gap-1">
                                <span
                                  className={`rounded-full border px-1.5 py-0.5 text-[9px] font-bold ${st.badgeClass}`}
                                >
                                  {st.label}
                                </span>
                                <span
                                  className={`rounded-full border px-1.5 py-0.5 text-[9px] font-semibold ${pay.badgeClass}`}
                                >
                                  {ord.payment_method} • {pay.label}
                                </span>
                                <span className="ml-auto text-[10px] text-[#756458]">
                                  {formatTimeWIB(ord.created_at)}
                                </span>
                              </div>
                            </li>
                          );
                        })}
                      </ul>
                    )}
                  </div>

                  {/* Close Session */}
                  <div className="space-y-2.5 rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-3.5">
                    <div className="flex items-center gap-1.5 text-xs font-bold text-[#2C1E16]">
                      <DoorClosed className="h-4 w-4 text-[#B8502C]" />
                      <span>Tutup Sesi Kunjungan</span>
                    </div>
                    <p className="text-[11px] text-[#756458]">
                      Semua pesanan harus sudah Disajikan & Lunas untuk penutupan normal.
                    </p>

                    {user.role_code === 'OWNER' && (
                      <label className="flex items-center gap-2 text-xs font-semibold text-[#991B1B]">
                        <input
                          type="checkbox"
                          checked={forceClose}
                          onChange={(e) => setForceClose(e.target.checked)}
                          className="accent-[#B42318]"
                        />
                        Force Close (Owner Override)
                      </label>
                    )}

                    {forceClose && (
                      <input
                        type="text"
                        value={reason}
                        onChange={(e) => setReason(e.target.value)}
                        placeholder="Alasan wajib untuk force close..."
                        className="h-9 w-full rounded-lg border border-[#FCA5A5] bg-white px-3 text-xs"
                      />
                    )}

                    <button
                      type="button"
                      disabled={closeMut.isPending || (forceClose && reason.trim().length < 3)}
                      onClick={() =>
                        closeMut.mutate({
                          id: activeTable.id,
                          force: forceClose,
                          reasonText: reason,
                        })
                      }
                      className={`h-10 w-full rounded-xl text-xs font-bold text-white disabled:opacity-50 ${
                        forceClose ? 'bg-[#B42318]' : 'bg-[#2C1E16] hover:bg-[#3F2C21]'
                      }`}
                    >
                      {forceClose ? 'Konfirmasi Force Close' : 'Tutup Sesi Meja'}
                    </button>
                  </div>

                  {/* Move Session */}
                  <div className="space-y-2.5 rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-3.5">
                    <div className="flex items-center gap-1.5 text-xs font-bold text-[#2C1E16]">
                      <ArrowRightLeft className="h-4 w-4 text-[#5C3D2E]" />
                      <span>Pindah Meja</span>
                    </div>
                    <select
                      value={targetTableId}
                      onChange={(e) => setTargetTableId(e.target.value)}
                      className="h-9 w-full rounded-lg border border-[#D8C9B6] bg-white px-2.5 text-xs font-semibold"
                    >
                      <option value="">-- Pilih Meja Tujuan (Kosong) --</option>
                      {availableTables.map((t) => (
                        <option key={t.id} value={t.id}>
                          {t.code} — {t.name}
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
                      disabled={!targetTableId || moveMut.isPending}
                      onClick={() =>
                        moveMut.mutate({
                          id: activeTable.id,
                          targetId: targetTableId,
                          reasonText: 'Pindah meja oleh kasir',
                        })
                      }
                      className="h-9 w-full rounded-xl border border-[#2C1E16] bg-white text-xs font-bold text-[#2C1E16] hover:bg-[#2C1E16] hover:text-white disabled:opacity-45"
                    >
                      Pindahkan Sesi ke Meja Ini
                    </button>
                  </div>
                </>
              )}
            </div>
          )}
        </section>
      </div>
    </main>
  );
}
