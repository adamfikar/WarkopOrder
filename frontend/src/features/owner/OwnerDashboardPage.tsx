import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { BarChart3, ChevronLeft, ChevronRight, History, ScrollText, Settings, UtensilsCrossed } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { MenuCatalogResponse, PaginatedOrdersResponse, StoreSettings } from '@/shared/types/api';
import {
  formatDateTimeWIB,
  formatRupiah,
  formatTimeWIB,
  getTodayWIBDateString,
  ORDER_STATUS_META,
  PAYMENT_STATUS_META,
} from '@/shared/utils/format';
import { StaffShell } from '@/shared/ui/StaffShell';

interface OwnerDashboard {
  period_days: number;
  sales: {
    total_orders: number;
    paid_orders: number;
    cancelled_orders: number;
    gross_sales: number;
    total_items_sold: number;
    avg_order_value: number;
  };
  payments: {
    cash_total: number;
    qris_total: number;
    refunds_total: number;
    review_count: number;
  };
  top_menus: { menu_name: string; qty_sold: number; revenue: number }[];
  low_stock_count: number;
  expenses_total: number;
  pending_opnames: number;
  recent_audit_logs: {
    id: string;
    actor_type: string;
    action: string;
    entity_type: string;
    reason: string;
    source: string;
    created_at: string;
  }[];
}

export function OwnerDashboardPage() {
  return (
    <StaffShell allowedRoles={['OWNER']}>
      {() => <OwnerContent />}
    </StaffShell>
  );
}

function OwnerContent() {
  const queryClient = useQueryClient();
  const [tab, setTab] = useState<'REPORT' | 'HISTORY' | 'MENU' | 'SETTINGS' | 'AUDIT'>('REPORT');
  const [days, setDays] = useState(7);
  const [histFrom, setHistFrom] = useState(() => getTodayWIBDateString(-6));
  const [histTo, setHistTo] = useState(() => getTodayWIBDateString(0));
  const [histGroup, setHistGroup] = useState<'ALL' | 'UNPAID' | 'DONE'>('ALL');
  const [histPage, setHistPage] = useState(1);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);
  const [settingsForm, setSettingsForm] = useState<StoreSettings | null>(null);
  const [priceEdits, setPriceEdits] = useState<Record<string, string>>({});

  const dashQuery = useQuery({
    queryKey: ['owner-dashboard', days],
    queryFn: () => apiRequest<OwnerDashboard>(`/api/v1/admin/dashboard?days=${days}`),
  });

  const historyQuery = useQuery({
    queryKey: ['owner-order-history', histFrom, histTo, histGroup, histPage],
    queryFn: () =>
      apiRequest<PaginatedOrdersResponse>(
        `/api/v1/orders?from=${encodeURIComponent(histFrom)}&to=${encodeURIComponent(histTo)}&status_group=${histGroup}&page=${histPage}&limit=10`,
      ),
    enabled: tab === 'HISTORY',
  });

  const menuQuery = useQuery({
    queryKey: ['public-menu'],
    queryFn: () => apiRequest<MenuCatalogResponse>('/api/v1/public/menu'),
    enabled: tab === 'MENU',
  });

  const storeQuery = useQuery({
    queryKey: ['public-store'],
    queryFn: () => apiRequest<StoreSettings>('/api/v1/public/store'),
    enabled: tab === 'SETTINGS',
  });

  useEffect(() => {
    if (storeQuery.data && !settingsForm) {
      setSettingsForm(storeQuery.data);
    }
  }, [storeQuery.data, settingsForm]);

  const saveSettingsMut = useMutation({
    mutationFn: (payload: StoreSettings) =>
      apiRequest<StoreSettings>('/api/v1/admin/settings', {
        method: 'PUT',
        body: JSON.stringify({
          ...payload,
          refund_approval_threshold: 50000,
          opname_approval_variance_threshold: 5,
        }),
      }),
    onSuccess: (updated) => {
      setSettingsForm(updated);
      setFeedback({ type: 'ok', text: 'Pengaturan toko berhasil disimpan & langsung berlaku.' });
      queryClient.invalidateQueries({ queryKey: ['public-store'] });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal simpan pengaturan.' }),
  });

  const updateMenuMut = useMutation({
    mutationFn: ({
      id,
      base_price,
      is_available,
      prep_time_minutes,
    }: {
      id: string;
      base_price: number;
      is_available: boolean;
      prep_time_minutes: number;
    }) =>
      apiRequest(`/api/v1/admin/menus/${id}`, {
        method: 'PATCH',
        body: JSON.stringify({
          base_price,
          is_available,
          prep_time_minutes,
          price_reason: 'Update dari Owner Dashboard',
        }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Menu & histori harga berhasil diperbarui.' });
      queryClient.invalidateQueries({ queryKey: ['public-menu'] });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal update menu.' }),
  });

  const dash = dashQuery.data;

  return (
    <main className="mx-auto max-w-7xl space-y-5 px-4 py-5 sm:px-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-extrabold tracking-tight text-[#2C1E16]">Owner Admin</h1>
          <p className="text-xs text-[#756458]">
            Laporan penjualan, master harga menu, pengaturan pajak dinamis, dan audit trail.
          </p>
        </div>

        <div className="flex flex-wrap gap-1.5 rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] p-1">
          {(
            [
              ['REPORT', 'Laporan', BarChart3],
              ['HISTORY', 'Riwayat Transaksi', History],
              ['MENU', 'Menu & Harga', UtensilsCrossed],
              ['SETTINGS', 'Pengaturan Toko', Settings],
              ['AUDIT', 'Audit Log', ScrollText],
            ] as const
          ).map(([k, label, Icon]) => (
            <button
              key={k}
              type="button"
              onClick={() => setTab(k)}
              className={`inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-lg px-3 text-xs font-bold ${
                tab === k ? 'bg-[#2C1E16] text-white' : 'text-[#5C3D2E] hover:bg-[#F1E8DC]'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              {label}
            </button>
          ))}
        </div>
      </div>

      {feedback && (
        <div
          role="status"
          className={`flex items-center justify-between rounded-xl border px-4 py-2.5 text-xs font-semibold ${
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

      {tab === 'REPORT' && dash && (
        <div className="space-y-5">
          <div className="flex items-center gap-2">
            {[1, 7, 30].map((d) => (
              <button
                key={d}
                type="button"
                onClick={() => setDays(d)}
                className={`cursor-pointer rounded-full border px-3 py-1 text-xs font-bold ${
                  days === d
                    ? 'border-[#2C1E16] bg-[#2C1E16] text-white'
                    : 'border-[#D8C9B6] bg-[#FFFDF9] text-[#5C3D2E]'
                }`}
              >
                {d === 1 ? '24 Jam' : `${d} Hari`}
              </button>
            ))}
          </div>

          <section className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4">
              <p className="text-[11px] font-bold text-[#756458]">Penjualan Kotor (Lunas)</p>
              <p className="font-num mt-1 text-xl font-extrabold text-[#2C1E16]">
                {formatRupiah(dash.sales.gross_sales)}
              </p>
              <p className="mt-1 text-[11px] text-[#756458]">
                {dash.sales.paid_orders} order lunas • {dash.sales.total_items_sold} item
              </p>
            </div>
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4">
              <p className="text-[11px] font-bold text-[#756458]">Rata-rata Order</p>
              <p className="font-num mt-1 text-xl font-extrabold text-[#2C1E16]">
                {formatRupiah(dash.sales.avg_order_value)}
              </p>
              <p className="mt-1 text-[11px] text-[#756458]">
                Batal: {dash.sales.cancelled_orders} order
              </p>
            </div>
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4">
              <p className="text-[11px] font-bold text-[#756458]">Tunai vs QRIS</p>
              <p className="font-num mt-1 text-xs font-bold text-[#1D5B3E]">
                Tunai: {formatRupiah(dash.payments.cash_total)}
              </p>
              <p className="font-num mt-0.5 text-xs font-bold text-[#B8502C]">
                QRIS: {formatRupiah(dash.payments.qris_total)}
              </p>
              <p className="font-num mt-0.5 text-[11px] text-[#756458]">
                Refund: {formatRupiah(dash.payments.refunds_total)}
              </p>
            </div>
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4">
              <p className="text-[11px] font-bold text-[#756458]">Pengeluaran & Operasional</p>
              <p className="font-num mt-1 text-xl font-extrabold text-[#B42318]">
                {formatRupiah(dash.expenses_total)}
              </p>
              <p className="mt-1 text-[11px] text-[#756458]">
                Stok menipis: {dash.low_stock_count} • Opname pending: {dash.pending_opnames}
              </p>
            </div>
          </section>

          <section className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5">
            <h2 className="text-xs font-bold uppercase tracking-wider text-[#756458]">
              Menu Terlaris ({days} Hari)
            </h2>
            {dash.top_menus.length === 0 ? (
              <p className="py-6 text-center text-xs text-[#756458]">Belum ada penjualan lunas.</p>
            ) : (
              <table className="mt-3 w-full text-left text-xs">
                <thead className="border-b border-[#EFE7DC] text-[11px] text-[#756458]">
                  <tr>
                    <th className="py-2">Menu</th>
                    <th className="py-2 text-right">Qty Terjual</th>
                    <th className="py-2 text-right">Kontribusi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#EFE7DC]">
                  {dash.top_menus.map((m) => (
                    <tr key={m.menu_name}>
                      <td className="py-2.5 font-bold text-[#2C1E16]">{m.menu_name}</td>
                      <td className="font-num py-2.5 text-right font-semibold">{m.qty_sold}</td>
                      <td className="font-num py-2.5 text-right font-bold text-[#5C3D2E]">
                        {formatRupiah(m.revenue)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </section>
        </div>
      )}

      {tab === 'HISTORY' && (
        <section className="space-y-4">
          <div className="flex flex-wrap items-end gap-3 rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4 text-xs">
            <div>
              <label className="mb-1 block font-bold text-[#756458]">Dari Tanggal</label>
              <input
                type="date"
                value={histFrom}
                onChange={(e) => {
                  setHistFrom(e.target.value);
                  setHistPage(1);
                }}
                className="font-num h-9 rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold"
              />
            </div>
            <div>
              <label className="mb-1 block font-bold text-[#756458]">Sampai Tanggal</label>
              <input
                type="date"
                value={histTo}
                onChange={(e) => {
                  setHistTo(e.target.value);
                  setHistPage(1);
                }}
                className="font-num h-9 rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold"
              />
            </div>
            <div>
              <label className="mb-1 block font-bold text-[#756458]">Filter Status</label>
              <select
                value={histGroup}
                onChange={(e) => {
                  setHistGroup(e.target.value as 'ALL' | 'UNPAID' | 'DONE');
                  setHistPage(1);
                }}
                className="h-9 rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold"
              >
                <option value="ALL">Semua Transaksi</option>
                <option value="DONE">Selesai / Batal</option>
                <option value="UNPAID">Belum Lunas</option>
              </select>
            </div>
            <div className="ml-auto text-right">
              <p className="text-[11px] text-[#756458]">Total Ditemukan</p>
              <p className="font-num text-sm font-extrabold text-[#2C1E16]">
                {historyQuery.data?.total ?? 0} transaksi
              </p>
            </div>
          </div>

          <div className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9]">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
                <tr>
                  <th className="px-4 py-3">Order & Waktu</th>
                  <th className="px-4 py-3">Meja / Jenis</th>
                  <th className="px-4 py-3">Item</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-4 py-3">Pembayaran</th>
                  <th className="px-4 py-3 text-right">Total</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EFE7DC]">
                {(historyQuery.data?.items ?? []).length === 0 ? (
                  <tr>
                    <td colSpan={6} className="px-4 py-10 text-center text-[#756458]">
                      Tidak ada transaksi pada rentang tanggal ini.
                    </td>
                  </tr>
                ) : (
                  (historyQuery.data?.items ?? []).map((ord) => {
                    const st = ORDER_STATUS_META[ord.status] ?? ORDER_STATUS_META.NEW;
                    const pay =
                      PAYMENT_STATUS_META[ord.payment_status] ?? PAYMENT_STATUS_META.UNPAID;
                    return (
                      <tr key={ord.id} className="hover:bg-[#FAF7F2]/60">
                        <td className="px-4 py-3">
                          <p className="font-num font-bold text-[#2C1E16]">{ord.order_number}</p>
                          <p className="text-[11px] text-[#756458]">
                            {formatDateTimeWIB(ord.created_at)}
                          </p>
                        </td>
                        <td className="px-4 py-3 font-semibold text-[#5C3D2E]">
                          {ord.table_name || 'Takeaway'}
                        </td>
                        <td className="px-4 py-3 text-[#5C3D2E]">
                          {ord.items.map((it) => `${it.quantity}x ${it.menu_name}`).join(', ')}
                        </td>
                        <td className="px-4 py-3">
                          <span
                            className={`rounded-full border px-2 py-0.5 text-[10px] font-bold ${st.badgeClass}`}
                          >
                            {st.label}
                          </span>
                        </td>
                        <td className="px-4 py-3">
                          <span
                            className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${pay.badgeClass}`}
                          >
                            {ord.payment_method} • {pay.label}
                          </span>
                        </td>
                        <td className="font-num px-4 py-3 text-right font-extrabold text-[#2C1E16]">
                          {formatRupiah(ord.total_amount)}
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>

          {(historyQuery.data?.total ?? 0) > 0 && (
            <div className="flex items-center justify-between rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] px-4 py-2.5 text-xs">
              <span className="font-num text-[#756458]">
                Halaman <strong className="text-[#2C1E16]">{histPage}</strong> dari{' '}
                {historyQuery.data?.total_pages ?? 1}
              </span>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={histPage <= 1}
                  onClick={() => setHistPage((p) => Math.max(1, p - 1))}
                  className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold text-[#2C1E16] disabled:opacity-40"
                >
                  <ChevronLeft className="h-3.5 w-3.5" />
                  Prev
                </button>
                <button
                  type="button"
                  disabled={histPage >= (historyQuery.data?.total_pages ?? 1)}
                  onClick={() =>
                    setHistPage((p) => Math.min(historyQuery.data?.total_pages ?? 1, p + 1))
                  }
                  className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold text-[#2C1E16] disabled:opacity-40"
                >
                  Next
                  <ChevronRight className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          )}
        </section>
      )}

      {tab === 'MENU' && (
        <section className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9]">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
              <tr>
                <th className="px-4 py-3">Menu</th>
                <th className="px-4 py-3">Harga Dasar (Rp)</th>
                <th className="px-4 py-3">Ketersediaan</th>
                <th className="px-4 py-3 text-right">Simpan</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#EFE7DC]">
              {(menuQuery.data?.menus ?? []).map((m) => {
                const draftPrice = priceEdits[m.id] ?? String(m.base_price);
                return (
                  <tr key={m.id}>
                    <td className="px-4 py-3">
                      <p className="font-bold text-[#2C1E16]">{m.name}</p>
                      <p className="font-num text-[10px] text-[#756458]">{m.sku}</p>
                    </td>
                    <td className="px-4 py-3">
                      <input
                        type="number"
                        min={0}
                        value={draftPrice}
                        onChange={(e) =>
                          setPriceEdits((prev) => ({ ...prev, [m.id]: e.target.value }))
                        }
                        className="font-num h-9 w-32 rounded-lg border border-[#D8C9B6] px-2.5 font-bold"
                      />
                    </td>
                    <td className="px-4 py-3">
                      <button
                        type="button"
                        onClick={() =>
                          updateMenuMut.mutate({
                            id: m.id,
                            base_price: Number(draftPrice),
                            is_available: !m.is_available,
                            prep_time_minutes: m.prep_time_minutes,
                          })
                        }
                        className={`cursor-pointer rounded-full px-3 py-1 text-[11px] font-bold ${
                          m.is_available
                            ? 'bg-[#E6F4EC] text-[#1D5B3E]'
                            : 'bg-[#FEE2E2] text-[#991B1B]'
                        }`}
                      >
                        {m.is_available ? 'Tersedia' : 'Habis'}
                      </button>
                    </td>
                    <td className="px-4 py-3 text-right">
                      <button
                        type="button"
                        disabled={updateMenuMut.isPending}
                        onClick={() =>
                          updateMenuMut.mutate({
                            id: m.id,
                            base_price: Number(draftPrice),
                            is_available: m.is_available,
                            prep_time_minutes: m.prep_time_minutes,
                          })
                        }
                        className="cursor-pointer rounded-lg bg-[#2C1E16] px-3 py-1.5 text-[11px] font-bold text-white"
                      >
                        Simpan Harga
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </section>
      )}

      {tab === 'SETTINGS' && settingsForm && (
        <section className="max-w-2xl rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-6 text-xs">
          <h2 className="text-sm font-extrabold text-[#2C1E16]">
            Pengaturan Outlet & Pajak Dinamis
          </h2>
          <p className="mt-0.5 text-[#756458]">
            Pajak & Service Charge default 0% dan dapat diaktifkan kapan saja di sini tanpa ubah kode.
          </p>

          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <div>
              <label className="mb-1 block font-bold">Nama Outlet</label>
              <input
                type="text"
                value={settingsForm.outlet_name}
                onChange={(e) => setSettingsForm({ ...settingsForm, outlet_name: e.target.value })}
                className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
              />
            </div>
            <div>
              <label className="mb-1 block font-bold">Tagline</label>
              <input
                type="text"
                value={settingsForm.outlet_tagline}
                onChange={(e) =>
                  setSettingsForm({ ...settingsForm, outlet_tagline: e.target.value })
                }
                className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
              />
            </div>
            <div>
              <label className="mb-1 block font-bold">Pajak (%)</label>
              <input
                type="number"
                min={0}
                max={100}
                step="0.5"
                value={settingsForm.tax_rate_percent}
                onChange={(e) =>
                  setSettingsForm({ ...settingsForm, tax_rate_percent: Number(e.target.value) })
                }
                className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
              />
            </div>
            <div>
              <label className="mb-1 block font-bold">Service Charge (%)</label>
              <input
                type="number"
                min={0}
                max={100}
                step="0.5"
                value={settingsForm.service_charge_percent}
                onChange={(e) =>
                  setSettingsForm({
                    ...settingsForm,
                    service_charge_percent: Number(e.target.value),
                  })
                }
                className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
              />
            </div>
            <div>
              <label className="mb-1 block font-bold">Biaya Kemasan Takeaway (Rp)</label>
              <input
                type="number"
                min={0}
                value={settingsForm.packaging_fee_amount}
                onChange={(e) =>
                  setSettingsForm({
                    ...settingsForm,
                    packaging_fee_amount: Number(e.target.value),
                  })
                }
                className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
              />
            </div>
            <div>
              <label className="mb-1 block font-bold">Batas Waktu QRIS (menit)</label>
              <input
                type="number"
                min={1}
                max={120}
                value={settingsForm.qris_expiry_minutes}
                onChange={(e) =>
                  setSettingsForm({ ...settingsForm, qris_expiry_minutes: Number(e.target.value) })
                }
                className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
              />
            </div>
            <div className="sm:col-span-2">
              <label className="mb-1 block font-bold">
                Maksimal Order Menunggu Bayar per Meja (Anti-Fake Order)
              </label>
              <input
                type="number"
                min={0}
                max={50}
                value={settingsForm.max_pending_orders_per_table}
                onChange={(e) =>
                  setSettingsForm({
                    ...settingsForm,
                    max_pending_orders_per_table: Number(e.target.value),
                  })
                }
                className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
              />
              <p className="mt-1 text-[11px] text-[#756458]">
                Isi 0 untuk tanpa batas. Default: 2 pesanan belum dibayar per meja.
              </p>
            </div>
          </div>

          <div className="mt-4 space-y-2 border-t border-[#EFE7DC] pt-4">
            <label className="flex items-center gap-2 font-semibold">
              <input
                type="checkbox"
                checked={settingsForm.require_open_shift_for_qr}
                onChange={(e) =>
                  setSettingsForm({
                    ...settingsForm,
                    require_open_shift_for_qr: e.target.checked,
                  })
                }
                className="accent-[#B8502C]"
              />
              Wajib Shift Kasir Terbuka untuk Order QR (otomatis tutup saat Daily Closing)
            </label>
            <label className="flex items-center gap-2 font-semibold">
              <input
                type="checkbox"
                checked={settingsForm.require_payment_before_kitchen_qris}
                onChange={(e) =>
                  setSettingsForm({
                    ...settingsForm,
                    require_payment_before_kitchen_qris: e.target.checked,
                  })
                }
                className="accent-[#B8502C]"
              />
              Wajib lunas QRIS sebelum masuk KDS Dapur
            </label>
            <label className="flex items-center gap-2 font-semibold">
              <input
                type="checkbox"
                checked={settingsForm.require_payment_before_kitchen_cash}
                onChange={(e) =>
                  setSettingsForm({
                    ...settingsForm,
                    require_payment_before_kitchen_cash: e.target.checked,
                  })
                }
                className="accent-[#B8502C]"
              />
              Wajib konfirmasi Tunai di Kasir sebelum masuk KDS Dapur
            </label>
            <label className="flex items-center gap-2 font-semibold">
              <input
                type="checkbox"
                checked={settingsForm.allow_negative_stock}
                onChange={(e) =>
                  setSettingsForm({ ...settingsForm, allow_negative_stock: e.target.checked })
                }
                className="accent-[#B8502C]"
              />
              Izinkan stok negatif (jika mati, order otomatis ditolak saat stok bahan habis)
            </label>
          </div>

          <button
            type="button"
            disabled={saveSettingsMut.isPending}
            onClick={() => saveSettingsMut.mutate(settingsForm)}
            className="mt-5 h-11 w-full cursor-pointer rounded-xl bg-[#B8502C] font-bold text-white hover:bg-[#9A3F20]"
          >
            {saveSettingsMut.isPending ? 'Menyimpan...' : 'Simpan Pengaturan Outlet'}
          </button>
        </section>
      )}

      {tab === 'AUDIT' && dash && (
        <section className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9]">
          <table className="w-full text-left text-xs">
            <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
              <tr>
                <th className="px-4 py-3">Waktu</th>
                <th className="px-4 py-3">Aksi</th>
                <th className="px-4 py-3">Entitas</th>
                <th className="px-4 py-3">Sumber</th>
                <th className="px-4 py-3">Alasan</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#EFE7DC]">
              {dash.recent_audit_logs.map((a) => (
                <tr key={a.id}>
                  <td className="font-num px-4 py-2.5 text-[#756458]">
                    {formatTimeWIB(a.created_at)}
                  </td>
                  <td className="font-num px-4 py-2.5 font-bold text-[#2C1E16]">{a.action}</td>
                  <td className="px-4 py-2.5 text-[#5C3D2E]">{a.entity_type}</td>
                  <td className="px-4 py-2.5 text-[#756458]">{a.source}</td>
                  <td className="px-4 py-2.5 text-[#5C3D2E]">{a.reason || '-'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}
    </main>
  );
}
