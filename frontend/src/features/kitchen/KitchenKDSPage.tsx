import { useEffect, useMemo, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { AlertTriangle, Check, ChefHat, Clock, Flame, Utensils } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import { StaffShell } from '@/shared/ui/StaffShell';

interface QueueItemModifier {
  group_name: string;
  option_name: string;
}

interface QueueItem {
  id: string;
  order_id: string;
  menu_name: string;
  quantity: number;
  item_note: string;
  status: 'NEW' | 'COOKING' | 'READY' | 'SERVED';
  prep_time_minutes: number;
  accepted_at?: string;
  cooking_started_at?: string;
  ready_at?: string;
  served_at?: string;
  modifiers: QueueItemModifier[];
}

interface QueueTicket {
  order_id: string;
  order_number: string;
  order_type: 'DINE_IN' | 'TAKEAWAY';
  table_code?: string;
  table_name?: string;
  customer_name: string;
  customer_note: string;
  order_status: 'NEW' | 'COOKING' | 'READY';
  payment_status: string;
  created_at: string;
  items: QueueItem[];
}

type KdsFilter = 'ALL' | 'NEW' | 'COOKING' | 'READY';

function formatElapsed(createdIso: string, nowMs: number): { text: string; minutes: number } {
  const diffSec = Math.max(0, Math.floor((nowMs - new Date(createdIso).getTime()) / 1000));
  const mins = Math.floor(diffSec / 60);
  const secs = diffSec % 60;
  return {
    text: `${String(mins).padStart(2, '0')}:${String(secs).padStart(2, '0')}`,
    minutes: mins,
  };
}

export function KitchenKDSPage() {
  return <StaffShell dark allowedRoles={['KITCHEN', 'OWNER']}>{() => <KdsBoard />}</StaffShell>;
}

function KdsBoard() {
  const queryClient = useQueryClient();
  const [filter, setFilter] = useState<KdsFilter>('ALL');
  const [nowMs, setNowMs] = useState(() => Date.now());
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    const id = window.setInterval(() => setNowMs(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, []);

  const queueQuery = useQuery({
    queryKey: ['kitchen-queue'],
    queryFn: () => apiRequest<QueueTicket[]>('/api/v1/kitchen/queue'),
    refetchInterval: 8000,
  });

  const updateStatusMut = useMutation({
    mutationFn: ({ itemId, status }: { itemId: string; status: 'COOKING' | 'READY' | 'SERVED' }) =>
      apiRequest(`/api/v1/kitchen/items/${itemId}/status`, {
        method: 'PATCH',
        body: JSON.stringify({ status }),
      }),
    onSuccess: () => {
      setErrorMsg('');
      queryClient.invalidateQueries({ queryKey: ['kitchen-queue'] });
      queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
    },
    onError: (err) => {
      setErrorMsg(err instanceof ApiError ? err.message : 'Gagal memperbarui status item.');
    },
  });

  const tickets = useMemo(() => {
    const list = queueQuery.data ?? [];
    if (filter === 'ALL') return list;
    return list.filter((tk) => tk.order_status === filter);
  }, [queueQuery.data, filter]);

  const counts = useMemo(() => {
    const all = queueQuery.data ?? [];
    return {
      ALL: all.length,
      NEW: all.filter((t) => t.order_status === 'NEW').length,
      COOKING: all.filter((t) => t.order_status === 'COOKING').length,
      READY: all.filter((t) => t.order_status === 'READY').length,
    };
  }, [queueQuery.data]);

  return (
    <main className="mx-auto max-w-7xl px-4 py-5 sm:px-6">
      {/* Filter Bar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {(
            [
              ['ALL', 'Semua Antrean'],
              ['NEW', 'Baru Masuk'],
              ['COOKING', 'Sedang Dimasak'],
              ['READY', 'Siap Saji'],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => setFilter(key)}
              className={`inline-flex items-center gap-2 rounded-xl border px-3.5 py-2 text-xs font-bold transition-colors ${
                filter === key
                  ? 'border-[#C85A32] bg-[#C85A32] text-white'
                  : 'border-[#332D28] bg-[#211E1B] text-[#D6C7B8] hover:bg-[#2C2723]'
              }`}
            >
              <span>{label}</span>
              <span className="font-num rounded bg-black/25 px-1.5 py-0.5 text-[11px]">
                {counts[key]}
              </span>
            </button>
          ))}
        </div>

        <p className="text-xs text-[#9C8E82]">
          Urutan prioritas: terlama di kiri • Ketuk tombol per item
        </p>
      </div>

      {errorMsg && (
        <div
          role="alert"
          className="mt-4 rounded-xl border border-[#7F1D1D] bg-[#3B1515] px-4 py-2.5 text-xs font-semibold text-[#FCA5A5]"
        >
          {errorMsg}
        </div>
      )}

      {/* Tickets Grid */}
      {tickets.length === 0 ? (
        <div className="mt-8 rounded-2xl border border-[#2E2823] bg-[#211E1B] p-14 text-center">
          <ChefHat className="mx-auto h-9 w-9 text-[#6E6259]" />
          <p className="mt-3 text-base font-bold text-[#E6DBD0]">Dapur sedang kosong</p>
          <p className="mt-1 text-xs text-[#9C8E82]">
            Pesanan baru akan muncul otomatis di papan ini secara realtime.
          </p>
        </div>
      ) : (
        <div className="mt-5 grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {tickets.map((tk) => {
            const maxPrep = Math.max(...tk.items.map((i) => i.prep_time_minutes || 5), 5);
            const elapsed = formatElapsed(tk.created_at, nowMs);
            const isOverdue = elapsed.minutes >= maxPrep && tk.order_status !== 'READY';

            return (
              <article
                key={tk.order_id}
                className={`flex flex-col overflow-hidden rounded-2xl border bg-[#211E1B] ${
                  isOverdue ? 'border-[#DC2626]' : 'border-[#332D28]'
                }`}
              >
                {/* Ticket Header */}
                <div
                  className={`flex items-start justify-between gap-2 border-b px-4 py-3 ${
                    isOverdue
                      ? 'border-[#7F1D1D] bg-[#3A1616]'
                      : tk.order_status === 'READY'
                        ? 'border-[#1E4D36] bg-[#163325]'
                        : 'border-[#332D28] bg-[#292420]'
                  }`}
                >
                  <div>
                    <div className="flex items-center gap-2">
                      <span className="font-num text-base font-extrabold text-[#FAF5EE]">
                        {tk.order_number}
                      </span>
                      <span className="rounded bg-[#3B332D] px-2 py-0.5 text-[11px] font-bold text-[#F5D08A]">
                        {tk.order_type === 'TAKEAWAY' ? 'TAKEAWAY' : tk.table_code || 'DINE-IN'}
                      </span>
                    </div>
                    {tk.customer_name && (
                      <p className="mt-0.5 text-xs text-[#C7B9AC]">{tk.customer_name}</p>
                    )}
                  </div>

                  <div className="text-right">
                    <div
                      className={`font-num inline-flex items-center gap-1 text-sm font-extrabold ${
                        isOverdue ? 'text-[#FCA5A5]' : 'text-[#FDE68A]'
                      }`}
                    >
                      {isOverdue ? (
                        <AlertTriangle className="h-3.5 w-3.5" />
                      ) : (
                        <Clock className="h-3.5 w-3.5" />
                      )}
                      {elapsed.text}
                    </div>
                    <p className="text-[10px] font-semibold text-[#A89B90]">
                      Est. {maxPrep} mnt {isOverdue ? '• LEWAT' : ''}
                    </p>
                  </div>
                </div>

                {tk.customer_note && (
                  <div className="border-b border-[#332D28] bg-[#2D2418] px-4 py-2 text-xs font-semibold text-[#FDE68A]">
                    Catatan order: {tk.customer_note}
                  </div>
                )}

                {/* Per-item KDS List */}
                <ul className="divide-y divide-[#2E2823] px-4 py-1">
                  {tk.items.map((item) => (
                    <li key={item.id} className="py-3">
                      <div className="flex items-start justify-between gap-3">
                        <div className="min-w-0 flex-1">
                          <p className="text-sm font-bold text-[#FAF5EE]">
                            <span className="font-num mr-1.5 text-base font-extrabold text-[#F59E0B]">
                              {item.quantity}x
                            </span>
                            {item.menu_name}
                          </p>
                          {item.modifiers.length > 0 && (
                            <p className="mt-1 text-xs font-medium text-[#D6C7B8]">
                              {item.modifiers.map((m) => m.option_name).join(' • ')}
                            </p>
                          )}
                          {item.item_note && (
                            <p className="mt-1 inline-block rounded bg-[#3B2A14] px-2 py-0.5 text-xs font-bold text-[#FDE68A]">
                              Note: {item.item_note}
                            </p>
                          )}
                        </div>

                        {/* Item Action Button */}
                        <div className="shrink-0">
                          {item.status === 'NEW' && (
                            <button
                              type="button"
                              disabled={updateStatusMut.isPending}
                              onClick={() =>
                                updateStatusMut.mutate({ itemId: item.id, status: 'COOKING' })
                              }
                              className="inline-flex h-10 items-center gap-1.5 rounded-xl bg-[#C85A32] px-3.5 text-xs font-extrabold text-white transition-colors hover:bg-[#B04B27] disabled:opacity-50"
                            >
                              <Flame className="h-3.5 w-3.5" />
                              Masak
                            </button>
                          )}

                          {item.status === 'COOKING' && (
                            <button
                              type="button"
                              disabled={updateStatusMut.isPending}
                              onClick={() =>
                                updateStatusMut.mutate({ itemId: item.id, status: 'READY' })
                              }
                              className="inline-flex h-10 items-center gap-1.5 rounded-xl bg-[#2E7D52] px-3.5 text-xs font-extrabold text-white transition-colors hover:bg-[#256643] disabled:opacity-50"
                            >
                              <Check className="h-3.5 w-3.5" />
                              Siap
                            </button>
                          )}

                          {item.status === 'READY' && (
                            <button
                              type="button"
                              disabled={updateStatusMut.isPending}
                              onClick={() =>
                                updateStatusMut.mutate({ itemId: item.id, status: 'SERVED' })
                              }
                              className="inline-flex h-10 items-center gap-1.5 rounded-xl border border-[#4D8F6B] bg-[#163325] px-3 text-xs font-bold text-[#86EFAC] hover:bg-[#1E4733] disabled:opacity-50"
                            >
                              <Utensils className="h-3.5 w-3.5" />
                              Sajikan
                            </button>
                          )}

                          {item.status === 'SERVED' && (
                            <span className="inline-flex h-8 items-center rounded-lg bg-[#2A2521] px-2.5 text-[11px] font-bold text-[#8E8277]">
                              Disajikan
                            </span>
                          )}
                        </div>
                      </div>
                    </li>
                  ))}
                </ul>
              </article>
            );
          })}
        </div>
      )}
    </main>
  );
}
