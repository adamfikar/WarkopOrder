import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { AlertTriangle, CheckCircle2, ChevronLeft, ChevronRight, ClipboardCheck, History, Package } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { StaffPrincipal } from '@/shared/types/api';
import { APPROVAL_STATUS_LABEL, formatTimeWIB, STOCK_MOVEMENT_LABEL } from '@/shared/utils/format';
import { StaffShell } from '@/shared/ui/StaffShell';

interface Ingredient {
  id: string;
  code: string;
  name: string;
  base_unit: string;
  on_hand_qty: number;
  reserved_qty: number;
  available_qty: number;
  min_stock_qty: number;
  unit_cost: number;
  is_low_stock: boolean;
}

interface StockUnit {
  id: string;
  code: string;
  name: string;
  base_unit_code: string;
  conversion_factor: number;
}

interface StockLog {
  id: string;
  ingredient_code: string;
  ingredient_name: string;
  base_unit: string;
  movement_type: string;
  qty_delta: number;
  qty_before: number;
  qty_after: number;
  reference_type: string;
  order_number?: string;
  menu_name?: string;
  reason: string;
  created_at: string;
}

interface PaginatedStockLogs {
  items: StockLog[];
  page: number;
  limit: number;
  total: number;
  total_pages: number;
}

interface OpnameDetail {
  id: string;
  ingredient_code: string;
  ingredient_name: string;
  base_unit: string;
  system_qty: number;
  physical_qty: number;
  variance_qty: number;
  reason: string;
}

interface Opname {
  id: string;
  opname_number: string;
  status: string;
  note: string;
  created_at: string;
  details: OpnameDetail[];
}

export function InventoryPage() {
  return (
    <StaffShell allowedRoles={['KITCHEN', 'OWNER']}>
      {(user) => <InventoryContent user={user} />}
    </StaffShell>
  );
}

function InventoryContent({ user }: { user: StaffPrincipal }) {
  const queryClient = useQueryClient();
  const [tab, setTab] = useState<'STOCK' | 'OPNAME' | 'LOGS'>('STOCK');
  const [logsPage, setLogsPage] = useState(1);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // Movement form
  const [ingId, setIngId] = useState('');
  const [moveType, setMoveType] = useState<'RESTOCK' | 'WASTE' | 'ADJUSTMENT'>('RESTOCK');
  const [qty, setQty] = useState('');
  const [unitCode, setUnitCode] = useState('');
  const [reason, setReason] = useState('');

  // Opname form
  const [opNote, setOpNote] = useState('');
  const [opIngId, setOpIngId] = useState('');
  const [opPhysical, setOpPhysical] = useState('');
  const [opReason, setOpReason] = useState('');

  const ingQuery = useQuery({
    queryKey: ['inv-ingredients'],
    queryFn: () => apiRequest<Ingredient[]>('/api/v1/inventory/ingredients'),
  });

  const unitsQuery = useQuery({
    queryKey: ['inv-units'],
    queryFn: () => apiRequest<StockUnit[]>('/api/v1/inventory/units'),
  });

  const logsQuery = useQuery({
    queryKey: ['inv-logs', logsPage],
    queryFn: () =>
      apiRequest<PaginatedStockLogs>(`/api/v1/inventory/logs?page=${logsPage}&limit=15`),
    enabled: tab === 'LOGS',
  });

  const opnamesQuery = useQuery({
    queryKey: ['inv-opnames'],
    queryFn: () => apiRequest<Opname[]>('/api/v1/inventory/opnames'),
    enabled: tab === 'OPNAME',
  });

  const ingredients = ingQuery.data ?? [];
  const selectedIng = ingredients.find((i) => i.id === ingId) ?? null;
  const compatibleUnits = (unitsQuery.data ?? []).filter(
    (u) => !selectedIng || u.base_unit_code === selectedIng.base_unit,
  );

  const refreshAll = () => {
    queryClient.invalidateQueries({ queryKey: ['inv-ingredients'] });
    queryClient.invalidateQueries({ queryKey: ['inv-logs'] });
    queryClient.invalidateQueries({ queryKey: ['inv-opnames'] });
  };

  const moveMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/inventory/movements', {
        method: 'POST',
        body: JSON.stringify({
          ingredient_id: ingId,
          movement_type: moveType,
          qty: Number(qty),
          unit_code: unitCode || selectedIng?.base_unit || '',
          unit_cost: 0,
          reason,
        }),
      }),
    onSuccess: () => {
      setFeedback({
        type: 'ok',
        text: `Mutasi ${STOCK_MOVEMENT_LABEL[moveType] ?? moveType} berhasil dicatat ke ledger stok.`,
      });
      setQty('');
      setReason('');
      refreshAll();
    },
    onError: (err) =>
      setFeedback({ type: 'err', text: err instanceof ApiError ? err.message : 'Gagal catat mutasi.' }),
  });

  const opnameMut = useMutation({
    mutationFn: () =>
      apiRequest<Opname>('/api/v1/inventory/opnames', {
        method: 'POST',
        body: JSON.stringify({
          note: opNote || 'Stock opname berkala',
          items: [
            {
              ingredient_id: opIngId,
              physical_qty: Number(opPhysical),
              reason: opReason || 'Hitung fisik gudang',
            },
          ],
        }),
      }),
    onSuccess: (res) => {
      setFeedback({
        type: 'ok',
        text: `Opname ${res.opname_number} tersimpan dengan status ${res.status}.`,
      });
      setOpPhysical('');
      setOpReason('');
      refreshAll();
    },
    onError: (err) =>
      setFeedback({ type: 'err', text: err instanceof ApiError ? err.message : 'Gagal simpan opname.' }),
  });

  const approveOpMut = useMutation({
    mutationFn: ({ id, approve }: { id: string; approve: boolean }) =>
      apiRequest(`/api/v1/inventory/opnames/${id}/approve`, {
        method: 'POST',
        body: JSON.stringify({ approve }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Status persetujuan stock opname diperbarui.' });
      refreshAll();
    },
    onError: (err) =>
      setFeedback({ type: 'err', text: err instanceof ApiError ? err.message : 'Gagal approve opname.' }),
  });

  return (
    <main className="mx-auto max-w-7xl space-y-5 px-4 py-5 sm:px-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-extrabold tracking-tight text-[#2C1E16]">
            Inventory & Stock Opname
          </h1>
          <p className="text-xs text-[#756458]">
            Kontrol bahan baku berbasis resep • Available = On Hand − Reserved
          </p>
        </div>

        <div className="flex gap-1.5 rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] p-1">
          {(
            [
              ['STOCK', 'Stok & Mutasi', Package],
              ['OPNAME', 'Stock Opname', ClipboardCheck],
              ['LOGS', 'Ledger Mutasi', History],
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

      {tab === 'STOCK' && (
        <div className="grid gap-5 lg:grid-cols-12">
          {/* Stock Table */}
          <section className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] lg:col-span-8">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
                <tr>
                  <th className="px-4 py-3">Bahan Baku</th>
                  <th className="px-4 py-3 text-right">On Hand</th>
                  <th className="px-4 py-3 text-right">Reserved</th>
                  <th className="px-4 py-3 text-right">Available</th>
                  <th className="px-4 py-3 text-right">Min</th>
                  <th className="px-4 py-3">Status</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EFE7DC]">
                {ingredients.map((ing) => (
                  <tr key={ing.id} className="hover:bg-[#FAF7F2]/60">
                    <td className="px-4 py-3">
                      <p className="font-bold text-[#2C1E16]">{ing.name}</p>
                      <p className="font-num text-[10px] text-[#756458]">
                        {ing.code} • {ing.base_unit}
                      </p>
                    </td>
                    <td className="font-num px-4 py-3 text-right font-semibold">
                      {ing.on_hand_qty}
                    </td>
                    <td className="font-num px-4 py-3 text-right text-[#B8502C]">
                      {ing.reserved_qty}
                    </td>
                    <td className="font-num px-4 py-3 text-right font-extrabold text-[#2C1E16]">
                      {ing.available_qty}
                    </td>
                    <td className="font-num px-4 py-3 text-right text-[#756458]">
                      {ing.min_stock_qty}
                    </td>
                    <td className="px-4 py-3">
                      {ing.is_low_stock ? (
                        <span className="inline-flex items-center gap-1 rounded-full bg-[#FEE2E2] px-2 py-0.5 text-[10px] font-bold text-[#991B1B]">
                          <AlertTriangle className="h-3 w-3" />
                          MENIPIS
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1 rounded-full bg-[#E6F4EC] px-2 py-0.5 text-[10px] font-bold text-[#1D5B3E]">
                          <CheckCircle2 className="h-3 w-3" />
                          AMAN
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>

          {/* Movement Form */}
          <section className="h-fit rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5 lg:col-span-4">
            <h2 className="text-sm font-extrabold text-[#2C1E16]">Catat Mutasi Stok</h2>
            <p className="mt-0.5 text-xs text-[#756458]">
              Mendukung konversi satuan otomatis (kg → gram, liter → ml, dus/tray → pcs).
            </p>

            <div className="mt-4 space-y-3 text-xs">
              <div className="grid grid-cols-3 gap-1 rounded-lg border border-[#E4D8C8] bg-[#FAF7F2] p-1">
                {(
                  [
                    ['RESTOCK', 'Stok Masuk'],
                    ['WASTE', 'Rusak'],
                    ['ADJUSTMENT', 'Koreksi'],
                  ] as const
                ).map(([t, label]) => (
                  <button
                    key={t}
                    type="button"
                    onClick={() => setMoveType(t)}
                    className={`h-8 cursor-pointer rounded-md text-[11px] font-bold ${
                      moveType === t ? 'bg-[#2C1E16] text-white' : 'text-[#5C3D2E]'
                    }`}
                  >
                    {label}
                  </button>
                ))}
              </div>

              <select
                value={ingId}
                onChange={(e) => {
                  setIngId(e.target.value);
                  setUnitCode('');
                }}
                className="h-10 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-semibold"
              >
                <option value="">-- Pilih Bahan Baku --</option>
                {ingredients.map((i) => (
                  <option key={i.id} value={i.id}>
                    {i.name} (sisa {i.available_qty} {i.base_unit})
                  </option>
                ))}
              </select>

              <div className="grid grid-cols-2 gap-2">
                <input
                  type="number"
                  step="any"
                  value={qty}
                  onChange={(e) => setQty(e.target.value)}
                  placeholder="Jumlah"
                  className="font-num h-10 rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-3 font-bold"
                />
                <select
                  value={unitCode || selectedIng?.base_unit || ''}
                  onChange={(e) => setUnitCode(e.target.value)}
                  className="h-10 rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-2.5 font-semibold"
                >
                  {compatibleUnits.map((u) => (
                    <option key={u.id} value={u.code}>
                      {u.code} ({u.conversion_factor} {u.base_unit_code})
                    </option>
                  ))}
                </select>
              </div>

              <input
                type="text"
                value={reason}
                onChange={(e) => setReason(e.target.value)}
                placeholder="Alasan (mis. Belanja pasar pagi / susu tumpah)"
                className="h-10 w-full rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-3"
              />

              <button
                type="button"
                disabled={!ingId || !qty || reason.trim().length < 3 || moveMut.isPending}
                onClick={() => moveMut.mutate()}
                className="h-10 w-full cursor-pointer rounded-xl bg-[#B8502C] font-bold text-white hover:bg-[#9A3F20] disabled:opacity-45"
              >
                {moveMut.isPending
                  ? 'Menyimpan...'
                  : `Simpan ${STOCK_MOVEMENT_LABEL[moveType] ?? moveType}`}
              </button>
            </div>
          </section>
        </div>
      )}

      {tab === 'OPNAME' && (
        <div className="grid gap-5 lg:grid-cols-12">
          <section className="h-fit rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5 lg:col-span-4">
            <h2 className="text-sm font-extrabold text-[#2C1E16]">Input Stock Opname</h2>
            <p className="mt-0.5 text-xs text-[#756458]">
              Selisih di atas threshold otomatis masuk antrean approval Owner.
            </p>
            <div className="mt-4 space-y-3 text-xs">
              <select
                value={opIngId}
                onChange={(e) => setOpIngId(e.target.value)}
                className="h-10 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-semibold"
              >
                <option value="">-- Pilih Bahan Baku --</option>
                {ingredients.map((i) => (
                  <option key={i.id} value={i.id}>
                    {i.name} (sistem: {i.on_hand_qty} {i.base_unit})
                  </option>
                ))}
              </select>
              <input
                type="number"
                min={0}
                step="any"
                value={opPhysical}
                onChange={(e) => setOpPhysical(e.target.value)}
                placeholder="Jumlah hitung fisik aktual"
                className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
              />
              <input
                type="text"
                value={opReason}
                onChange={(e) => setOpReason(e.target.value)}
                placeholder="Alasan selisih (jika ada)"
                className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
              />
              <input
                type="text"
                value={opNote}
                onChange={(e) => setOpNote(e.target.value)}
                placeholder="Catatan sesi opname (opsional)"
                className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
              />
              <button
                type="button"
                disabled={!opIngId || opPhysical === '' || opnameMut.isPending}
                onClick={() => opnameMut.mutate()}
                className="h-10 w-full cursor-pointer rounded-xl bg-[#2C1E16] font-bold text-white disabled:opacity-45"
              >
                {opnameMut.isPending ? 'Memproses...' : 'Kirim Stock Opname'}
              </button>
            </div>
          </section>

          <section className="space-y-3 lg:col-span-8">
            {(opnamesQuery.data ?? []).length === 0 ? (
              <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-10 text-center text-xs text-[#756458]">
                Belum ada histori stock opname.
              </div>
            ) : (
              (opnamesQuery.data ?? []).map((op) => (
                <article
                  key={op.id}
                  className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4 text-xs"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div>
                      <span className="font-num text-sm font-extrabold text-[#2C1E16]">
                        {op.opname_number}
                      </span>
                      <span className="ml-2 text-[#756458]">{formatTimeWIB(op.created_at)} WIB</span>
                    </div>
                    <div className="flex items-center gap-2">
                      <span className="rounded-full bg-[#F1E8DC] px-2.5 py-0.5 text-[10px] font-bold text-[#5C3D2E]">
                        {APPROVAL_STATUS_LABEL[op.status] ?? op.status}
                      </span>
                      {user.role_code === 'OWNER' && op.status === 'PENDING_APPROVAL' && (
                        <>
                          <button
                            type="button"
                            onClick={() => approveOpMut.mutate({ id: op.id, approve: true })}
                            className="cursor-pointer rounded-lg bg-[#2E6F4E] px-2.5 py-1 text-[11px] font-bold text-white"
                          >
                            Setujui & Post
                          </button>
                          <button
                            type="button"
                            onClick={() => approveOpMut.mutate({ id: op.id, approve: false })}
                            className="cursor-pointer rounded-lg border border-[#FCA5A5] bg-[#FEF2F2] px-2.5 py-1 text-[11px] font-bold text-[#B42318]"
                          >
                            Tolak
                          </button>
                        </>
                      )}
                    </div>
                  </div>
                  <ul className="mt-3 divide-y divide-[#EFE7DC]">
                    {op.details.map((d) => (
                      <li key={d.id} className="flex flex-wrap justify-between gap-2 py-2">
                        <span className="font-semibold text-[#2C1E16]">
                          {d.ingredient_name}{' '}
                          <span className="font-normal text-[#756458]">({d.reason})</span>
                        </span>
                        <span className="font-num">
                          Sistem {d.system_qty} → Fisik {d.physical_qty} (
                          <strong
                            className={
                              d.variance_qty < 0 ? 'text-[#B42318]' : 'text-[#1D5B3E]'
                            }
                          >
                            {d.variance_qty > 0 ? `+${d.variance_qty}` : d.variance_qty}{' '}
                            {d.base_unit}
                          </strong>
                          )
                        </span>
                      </li>
                    ))}
                  </ul>
                </article>
              ))
            )}
          </section>
        </div>
      )}

      {tab === 'LOGS' && (
        <section className="space-y-3">
          <div className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9]">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
                <tr>
                  <th className="px-4 py-3">Waktu</th>
                  <th className="px-4 py-3">Bahan</th>
                  <th className="px-4 py-3">Tipe</th>
                  <th className="px-4 py-3">Transaksi / Referensi</th>
                  <th className="px-4 py-3 text-right">Perubahan</th>
                  <th className="px-4 py-3 text-right">Sebelum → Sesudah</th>
                  <th className="px-4 py-3">Keterangan</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EFE7DC]">
                {(logsQuery.data?.items ?? []).map((l) => (
                  <tr key={l.id}>
                    <td className="font-num px-4 py-3 text-[#756458]">
                      {formatTimeWIB(l.created_at)}
                    </td>
                    <td className="px-4 py-3 font-bold text-[#2C1E16]">{l.ingredient_name}</td>
                    <td className="px-4 py-3">
                      <span className="rounded bg-[#F1E8DC] px-2 py-0.5 text-[10px] font-bold text-[#5C3D2E]">
                        {STOCK_MOVEMENT_LABEL[l.movement_type] ?? l.movement_type}
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      {l.order_number ? (
                        <div>
                          <span className="font-num font-bold text-[#B8502C]">{l.order_number}</span>
                          {l.menu_name && (
                            <p className="text-[11px] text-[#756458]">{l.menu_name}</p>
                          )}
                        </div>
                      ) : (
                        <span className="text-[#8C7A6B]">
                          {l.reference_type === 'STOCK_OPNAME' ? 'Stock Opname' : 'Input Manual'}
                        </span>
                      )}
                    </td>
                    <td
                      className={`font-num px-4 py-3 text-right font-bold ${
                        l.qty_delta < 0 ? 'text-[#B42318]' : 'text-[#1D5B3E]'
                      }`}
                    >
                      {l.qty_delta > 0 ? `+${l.qty_delta}` : l.qty_delta} {l.base_unit}
                    </td>
                    <td className="font-num px-4 py-3 text-right text-[#5C3D2E]">
                      {l.qty_before} → {l.qty_after}
                    </td>
                    <td className="px-4 py-3 text-[#5C3D2E]">{l.reason}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {(logsQuery.data?.total ?? 0) > 0 && (
            <div className="flex items-center justify-between rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] px-4 py-2.5 text-xs">
              <span className="font-num text-[#756458]">
                Halaman <strong className="text-[#2C1E16]">{logsPage}</strong> dari{' '}
                {logsQuery.data?.total_pages ?? 1} • {logsQuery.data?.total ?? 0} mutasi
              </span>
              <div className="flex items-center gap-1.5">
                <button
                  type="button"
                  disabled={logsPage <= 1}
                  onClick={() => setLogsPage((p) => Math.max(1, p - 1))}
                  className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold text-[#2C1E16] disabled:cursor-not-allowed disabled:opacity-40"
                >
                  <ChevronLeft className="h-3.5 w-3.5" />
                  Prev
                </button>
                <button
                  type="button"
                  disabled={logsPage >= (logsQuery.data?.total_pages ?? 1)}
                  onClick={() =>
                    setLogsPage((p) => Math.min(logsQuery.data?.total_pages ?? 1, p + 1))
                  }
                  className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold text-[#2C1E16] disabled:cursor-not-allowed disabled:opacity-40"
                >
                  Next
                  <ChevronRight className="h-3.5 w-3.5" />
                </button>
              </div>
            </div>
          )}
        </section>
      )}
    </main>
  );
}
