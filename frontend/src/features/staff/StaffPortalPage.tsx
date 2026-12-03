import { useNavigate } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { Coffee, LogOut, RefreshCw, Utensils } from 'lucide-react';
import { apiRequest } from '@/shared/api/client';
import type { OrderView, StaffPrincipal, TableInfo } from '@/shared/types/api';
import { formatRupiah, formatTimeWIB, ORDER_STATUS_META, PAYMENT_STATUS_META } from '@/shared/utils/format';

interface TableOverview extends TableInfo {
  session_opened_at?: string;
  active_orders: number;
}

export function StaffPortalPage({ area }: { area: 'cashier' | 'kitchen' | 'admin' }) {
  const navigate = useNavigate();

  const meQuery = useQuery({
    queryKey: ['auth-me'],
    queryFn: () => apiRequest<StaffPrincipal>('/api/v1/auth/me'),
    retry: false,
  });

  const tablesQuery = useQuery({
    queryKey: ['staff-tables'],
    queryFn: () => apiRequest<TableOverview[]>('/api/v1/tables'),
    enabled: meQuery.isSuccess,
    refetchInterval: 10000,
  });

  const ordersQuery = useQuery({
    queryKey: ['staff-orders'],
    queryFn: () => apiRequest<OrderView[]>('/api/v1/orders'),
    enabled: meQuery.isSuccess,
    refetchInterval: 8000,
  });

  async function handleLogout() {
    await apiRequest('/api/v1/auth/logout', { method: 'POST' }).catch(() => {});
    navigate('/login', { replace: true });
  }

  if (meQuery.isLoading) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[#FAF7F2]">
        <p className="text-sm text-[#756458]">Memuat sesi staf...</p>
      </div>
    );
  }

  if (meQuery.isError || !meQuery.data) {
    navigate('/login', { replace: true });
    return null;
  }

  const user = meQuery.data;
  const areaTitle =
    area === 'kitchen' ? 'Kitchen Display (KDS)' : area === 'admin' ? 'Owner Dashboard' : 'Kasir POS';

  return (
    <div className="min-h-screen bg-[#FAF7F2] text-[#2C1E16]">
      {/* Top Staff Navbar */}
      <header className="sticky top-0 z-20 border-b border-[#E4D8C8] bg-[#FFFDF9] px-5 py-3.5">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-[#2C1E16] text-[#F1E8DC]">
              <Coffee className="h-4 w-4" />
            </div>
            <div>
              <h1 className="text-sm font-extrabold tracking-tight">{areaTitle}</h1>
              <p className="text-[11px] text-[#756458]">
                {user.full_name} • <span className="font-semibold text-[#B8502C]">{user.role_name}</span>
              </p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => {
                tablesQuery.refetch();
                ordersQuery.refetch();
              }}
              className="inline-flex h-9 items-center gap-1.5 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-3 text-xs font-bold text-[#5C3D2E] hover:bg-[#F1E8DC]"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              Muat Ulang
            </button>
            <button
              type="button"
              onClick={handleLogout}
              className="inline-flex h-9 items-center gap-1.5 rounded-lg border border-[#E4D8C8] bg-[#FFFDF9] px-3 text-xs font-bold text-[#991B1B] hover:bg-[#FEE2E2]"
            >
              <LogOut className="h-3.5 w-3.5" />
              Keluar
            </button>
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-6xl space-y-6 px-5 py-6">
        {/* Tables Overview */}
        <section>
          <div className="mb-3 flex items-center justify-between">
            <h2 className="text-xs font-bold uppercase tracking-wider text-[#756458]">
              Status Meja (Live)
            </h2>
            <span className="text-xs text-[#756458]">Phase 1 Monitor • Aksi penuh di Phase 2</span>
          </div>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            {(tablesQuery.data ?? []).map((tb) => {
              const occupied = tb.status === 'OCCUPIED';
              return (
                <div
                  key={tb.id}
                  className={`rounded-xl border p-3.5 ${
                    occupied
                      ? 'border-[#D9A78B] bg-[#FDF2EC]'
                      : 'border-[#E4D8C8] bg-[#FFFDF9]'
                  }`}
                >
                  <div className="flex items-center justify-between">
                    <span className="font-num text-sm font-bold">{tb.code}</span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${
                        occupied
                          ? 'bg-[#B8502C] text-white'
                          : 'bg-[#E6F4EC] text-[#1D5B3E]'
                      }`}
                    >
                      {tb.status}
                    </span>
                  </div>
                  <p className="mt-1 text-xs text-[#5C3D2E]">{tb.name}</p>
                  <p className="mt-2 text-[11px] text-[#756458]">
                    Order aktif: <span className="font-num font-bold text-[#2C1E16]">{tb.active_orders}</span>
                  </p>
                </div>
              );
            })}
          </div>
        </section>

        {/* Recent Orders */}
        <section>
          <h2 className="mb-3 text-xs font-bold uppercase tracking-wider text-[#756458]">
            Pesanan Masuk Terbaru
          </h2>
          {(ordersQuery.data ?? []).length === 0 ? (
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-10 text-center">
              <Utensils className="mx-auto h-7 w-7 text-[#A39386]" />
              <p className="mt-2 text-sm font-semibold text-[#5C3D2E]">Belum ada pesanan masuk.</p>
              <p className="mt-1 text-xs text-[#756458]">
                Coba buat pesanan dari halaman QR Meja untuk melihatnya muncul di sini.
              </p>
            </div>
          ) : (
            <div className="grid gap-3 md:grid-cols-2">
              {(ordersQuery.data ?? []).map((ord) => {
                const st = ORDER_STATUS_META[ord.status] ?? ORDER_STATUS_META.NEW;
                const pay = PAYMENT_STATUS_META[ord.payment_status] ?? PAYMENT_STATUS_META.UNPAID;
                return (
                  <article
                    key={ord.id}
                    className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4"
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <span className="font-num text-sm font-extrabold">{ord.order_number}</span>
                        <p className="text-xs text-[#756458]">
                          {ord.table_name || 'Takeaway'} • {formatTimeWIB(ord.created_at)} WIB
                          {ord.customer_name ? ` • ${ord.customer_name}` : ''}
                        </p>
                      </div>
                      <div className="flex flex-col items-end gap-1">
                        <span className={`rounded-full border px-2 py-0.5 text-[10px] font-bold ${st.badgeClass}`}>
                          {st.label}
                        </span>
                        <span className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${pay.badgeClass}`}>
                          {ord.payment_method} • {pay.label}
                        </span>
                      </div>
                    </div>

                    <ul className="mt-3 space-y-1 border-t border-[#EFE7DC] pt-2.5 text-xs">
                      {ord.items.map((it) => (
                        <li key={it.id} className="flex justify-between gap-2">
                          <span className="text-[#2C1E16]">
                            <span className="font-num font-bold text-[#B8502C]">{it.quantity}x</span>{' '}
                            {it.menu_name}
                            {it.modifiers.length > 0 && (
                              <span className="text-[#756458]">
                                {' '}
                                ({it.modifiers.map((m) => m.option_name).join(', ')})
                              </span>
                            )}
                          </span>
                          <span className="font-num shrink-0 font-semibold">
                            {formatRupiah(it.final_amount)}
                          </span>
                        </li>
                      ))}
                    </ul>

                    <div className="receipt-divider mt-3 pt-2.5 flex items-center justify-between text-sm font-extrabold">
                      <span>Total</span>
                      <span className="font-num">{formatRupiah(ord.total_amount)}</span>
                    </div>
                  </article>
                );
              })}
            </div>
          )}
        </section>
      </main>
    </div>
  );
}
