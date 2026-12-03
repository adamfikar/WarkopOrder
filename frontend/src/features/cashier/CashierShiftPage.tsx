import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Banknote, DoorClosed, PlusCircle, ReceiptText } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import { formatRupiah, formatTimeWIB } from '@/shared/utils/format';
import { StaffShell } from '@/shared/ui/StaffShell';

interface CashMovement {
  id: string;
  movement_type: string;
  amount: number;
  note: string;
  created_at: string;
}

interface ShiftView {
  id: string;
  shift_number: string;
  opened_by_name: string;
  closed_by_name?: string;
  status: string;
  opening_cash: number;
  cash_in: number;
  cash_out: number;
  cash_sales: number;
  cash_refunds: number;
  expected_cash: number;
  actual_cash?: number;
  variance_amount?: number;
  variance_note: string;
  opened_at: string;
  closed_at?: string;
  movements?: CashMovement[];
}

interface ShiftOverview {
  active_shift: ShiftView | null;
  recent_shifts: ShiftView[];
}

interface Expense {
  id: string;
  category: string;
  description: string;
  amount: number;
  paid_from_cash_drawer: boolean;
  recorded_by_name: string;
  expense_date: string;
}

export function CashierShiftPage() {
  return (
    <StaffShell allowedRoles={['CASHIER', 'OWNER']}>
      {() => <ShiftContent />}
    </StaffShell>
  );
}

function ShiftContent() {
  const queryClient = useQueryClient();
  const [openingCash, setOpeningCash] = useState('200000');
  const [openNote, setOpenNote] = useState('');
  const [moveType, setMoveType] = useState<'CASH_IN' | 'CASH_OUT'>('CASH_OUT');
  const [moveAmount, setMoveAmount] = useState('');
  const [moveNote, setMoveNote] = useState('');
  const [actualCash, setActualCash] = useState('');
  const [varianceNote, setVarianceNote] = useState('');
  const [expCat, setExpCat] = useState('Belanja Bahan');
  const [expDesc, setExpDesc] = useState('');
  const [expAmount, setExpAmount] = useState('');
  const [expFromDrawer, setExpFromDrawer] = useState(true);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const shiftQuery = useQuery({
    queryKey: ['cashier-shifts'],
    queryFn: () => apiRequest<ShiftOverview>('/api/v1/cashier/shifts'),
  });

  const expQuery = useQuery({
    queryKey: ['cashier-expenses'],
    queryFn: () => apiRequest<Expense[]>('/api/v1/cashier/expenses'),
  });

  const refresh = () => {
    queryClient.invalidateQueries({ queryKey: ['cashier-shifts'] });
    queryClient.invalidateQueries({ queryKey: ['cashier-expenses'] });
  };

  const openMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/cashier/shifts/open', {
        method: 'POST',
        body: JSON.stringify({ opening_cash: Number(openingCash || 0), note: openNote }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Shift kasir berhasil dibuka.' });
      setOpenNote('');
      refresh();
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal buka shift.' }),
  });

  const moveMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/cashier/shifts/movements', {
        method: 'POST',
        body: JSON.stringify({
          movement_type: moveType,
          amount: Number(moveAmount),
          note: moveNote,
        }),
      }),
    onSuccess: () => {
      setFeedback({
        type: 'ok',
        text: `${moveType === 'CASH_IN' ? 'Kas Masuk' : 'Kas Keluar'} berhasil dicatat.`,
      });
      setMoveAmount('');
      setMoveNote('');
      refresh();
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal catat arus kas.' }),
  });

  const closeMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/cashier/shifts/close', {
        method: 'POST',
        body: JSON.stringify({
          actual_cash: Number(actualCash || 0),
          variance_note: varianceNote,
        }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Shift kasir berhasil ditutup & direkonsiliasi.' });
      setActualCash('');
      setVarianceNote('');
      refresh();
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal tutup shift.' }),
  });

  const expMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/cashier/expenses', {
        method: 'POST',
        body: JSON.stringify({
          category: expCat,
          description: expDesc,
          amount: Number(expAmount),
          paid_from_cash_drawer: expFromDrawer,
        }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Pengeluaran operasional tercatat.' });
      setExpDesc('');
      setExpAmount('');
      refresh();
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal catat pengeluaran.' }),
  });

  const active = shiftQuery.data?.active_shift ?? null;
  const liveVariance =
    active && actualCash !== '' ? Number(actualCash) - active.expected_cash : null;

  return (
    <main className="mx-auto max-w-7xl space-y-5 px-4 py-5 sm:px-6">
      <div>
        <h1 className="text-lg font-extrabold tracking-tight text-[#2C1E16]">
          Shift Kasir, Arus Kas & Tutup Harian
        </h1>
        <p className="text-xs text-[#756458]">
          Kas Seharusnya = Modal Awal + Kas Masuk − Kas Keluar + Penjualan Tunai − Refund Tunai
          (QRIS tercatat terpisah)
        </p>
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

      {!active ? (
        <section className="max-w-md rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-6">
          <div className="flex items-center gap-2 text-sm font-extrabold text-[#2C1E16]">
            <Banknote className="h-4 w-4 text-[#2E6F4E]" />
            <span>Buka Shift Kasir</span>
          </div>
          <p className="mt-1 text-xs text-[#756458]">
            Masukkan modal awal laci kas untuk memulai pencatatan transaksi tunai shift ini.
          </p>
          <div className="mt-4 space-y-3 text-xs">
            <div>
              <label className="mb-1 block font-bold text-[#2C1E16]">Modal Awal (Opening Cash)</label>
              <input
                type="number"
                min={0}
                value={openingCash}
                onChange={(e) => setOpeningCash(e.target.value)}
                className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 text-sm font-bold"
              />
            </div>
            <input
              type="text"
              value={openNote}
              onChange={(e) => setOpenNote(e.target.value)}
              placeholder="Catatan buka shift (opsional)"
              className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
            />
            <button
              type="button"
              disabled={openMut.isPending}
              onClick={() => openMut.mutate()}
              className="h-11 w-full cursor-pointer rounded-xl bg-[#2E6F4E] font-bold text-white hover:bg-[#23573C]"
            >
              {openMut.isPending ? 'Membuka...' : 'Buka Shift Sekarang'}
            </button>
          </div>
        </section>
      ) : (
        <div className="space-y-5">
          {/* Active Shift KPI Strip */}
          <section className="grid grid-cols-2 gap-3 sm:grid-cols-5">
            {[
              ['Modal Awal', active.opening_cash],
              ['Penjualan Tunai', active.cash_sales],
              ['Kas Masuk', active.cash_in],
              ['Kas Keluar', active.cash_out],
              ['Kas Seharusnya', active.expected_cash],
            ].map(([label, val], i) => (
              <div
                key={String(label)}
                className={`rounded-2xl border p-4 ${
                  i === 4
                    ? 'border-[#2C1E16] bg-[#2C1E16] text-white'
                    : 'border-[#E4D8C8] bg-[#FFFDF9] text-[#2C1E16]'
                }`}
              >
                <p className={`text-[11px] font-bold ${i === 4 ? 'text-[#D6C7B8]' : 'text-[#756458]'}`}>
                  {label}
                </p>
                <p className="font-num mt-1 text-base font-extrabold">{formatRupiah(Number(val))}</p>
              </div>
            ))}
          </section>

          <div className="grid gap-5 lg:grid-cols-3">
            {/* Cash In/Out */}
            <section className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5 text-xs">
              <div className="flex items-center gap-1.5 text-sm font-extrabold text-[#2C1E16]">
                <PlusCircle className="h-4 w-4 text-[#B8502C]" />
                <span>Kas Masuk / Kas Keluar</span>
              </div>
              <div className="mt-3 space-y-2.5">
                <div className="grid grid-cols-2 gap-1 rounded-lg border border-[#E4D8C8] bg-[#FAF7F2] p-1">
                  <button
                    type="button"
                    onClick={() => setMoveType('CASH_IN')}
                    className={`h-8 cursor-pointer rounded-md font-bold ${
                      moveType === 'CASH_IN' ? 'bg-[#2E6F4E] text-white' : 'text-[#5C3D2E]'
                    }`}
                  >
                    Kas Masuk
                  </button>
                  <button
                    type="button"
                    onClick={() => setMoveType('CASH_OUT')}
                    className={`h-8 cursor-pointer rounded-md font-bold ${
                      moveType === 'CASH_OUT' ? 'bg-[#B8502C] text-white' : 'text-[#5C3D2E]'
                    }`}
                  >
                    Kas Keluar
                  </button>
                </div>
                <input
                  type="number"
                  min={1}
                  value={moveAmount}
                  onChange={(e) => setMoveAmount(e.target.value)}
                  placeholder="Nominal Rp"
                  className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
                />
                <input
                  type="text"
                  value={moveNote}
                  onChange={(e) => setMoveNote(e.target.value)}
                  placeholder="Keterangan wajib (mis. Tambah kembalian)"
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
                />
                <button
                  type="button"
                  disabled={!moveAmount || moveNote.trim().length < 3 || moveMut.isPending}
                  onClick={() => moveMut.mutate()}
                  className="h-10 w-full cursor-pointer rounded-xl bg-[#2C1E16] font-bold text-white disabled:opacity-45"
                >
                  Catat {moveType === 'CASH_IN' ? 'Kas Masuk' : 'Kas Keluar'}
                </button>
              </div>
            </section>

            {/* Record Expense */}
            <section className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5 text-xs">
              <div className="flex items-center gap-1.5 text-sm font-extrabold text-[#2C1E16]">
                <ReceiptText className="h-4 w-4 text-[#5C3D2E]" />
                <span>Catat Pengeluaran</span>
              </div>
              <div className="mt-3 space-y-2.5">
                <select
                  value={expCat}
                  onChange={(e) => setExpCat(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-semibold"
                >
                  <option value="Belanja Bahan">Belanja Bahan</option>
                  <option value="Gas & Listrik">Gas & Listrik</option>
                  <option value="Es Batu & Galon">Es Batu & Galon</option>
                  <option value="Kebersihan & Lainnya">Kebersihan & Lainnya</option>
                </select>
                <input
                  type="text"
                  value={expDesc}
                  onChange={(e) => setExpDesc(e.target.value)}
                  placeholder="Deskripsi (mis. Beli 2 tabung gas 3kg)"
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
                />
                <input
                  type="number"
                  min={1}
                  value={expAmount}
                  onChange={(e) => setExpAmount(e.target.value)}
                  placeholder="Nominal Rp"
                  className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
                />
                <label className="flex items-center gap-2 font-semibold text-[#5C3D2E]">
                  <input
                    type="checkbox"
                    checked={expFromDrawer}
                    onChange={(e) => setExpFromDrawer(e.target.checked)}
                    className="accent-[#B8502C]"
                  />
                  Ambil dari laci kas (otomatis tercatat sebagai Kas Keluar)
                </label>
                <button
                  type="button"
                  disabled={!expAmount || expDesc.trim().length < 3 || expMut.isPending}
                  onClick={() => expMut.mutate()}
                  className="h-10 w-full cursor-pointer rounded-xl bg-[#B8502C] font-bold text-white disabled:opacity-45"
                >
                  Simpan Pengeluaran
                </button>
              </div>
            </section>

            {/* Close Shift / Daily Closing */}
            <section className="rounded-2xl border border-[#D9A78B] bg-[#FDF2EC]/60 p-5 text-xs">
              <div className="flex items-center gap-1.5 text-sm font-extrabold text-[#2C1E16]">
                <DoorClosed className="h-4 w-4 text-[#B8502C]" />
                <span>Tutup Shift (Hitung Laci Kas)</span>
              </div>
              <p className="mt-1 text-[11px] text-[#756458]">
                Shift {active.shift_number} • Dibuka {formatTimeWIB(active.opened_at)} WIB oleh{' '}
                {active.opened_by_name}
              </p>
              <div className="mt-3 space-y-2.5">
                <div className="flex gap-1.5">
                  <input
                    type="number"
                    min={0}
                    value={actualCash}
                    onChange={(e) => setActualCash(e.target.value)}
                    placeholder="Total uang fisik di laci (Rp)"
                    className="font-num h-10 flex-1 rounded-xl border border-[#D8C9B6] bg-white px-3 font-bold"
                  />
                  <button
                    type="button"
                    onClick={() => setActualCash(String(active.expected_cash))}
                    className="h-10 shrink-0 cursor-pointer rounded-xl border border-[#D8C9B6] bg-white px-2.5 text-[11px] font-bold text-[#5C3D2E] hover:bg-[#F1E8DC]"
                  >
                    Sesuai Kas
                  </button>
                </div>
                {liveVariance !== null && (
                  <p
                    className={`font-num font-bold ${
                      liveVariance === 0 ? 'text-[#1D5B3E]' : 'text-[#B42318]'
                    }`}
                  >
                    Selisih Kas:{' '}
                    {liveVariance === 0
                      ? 'Pas (Rp 0)'
                      : liveVariance > 0
                        ? `+${formatRupiah(liveVariance)}`
                        : formatRupiah(liveVariance)}
                  </p>
                )}
                <input
                  type="text"
                  value={varianceNote}
                  onChange={(e) => setVarianceNote(e.target.value)}
                  placeholder="Catatan selisih (wajib jika selisih ≠ 0)"
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] bg-white px-3"
                />
                <button
                  type="button"
                  disabled={actualCash === '' || closeMut.isPending}
                  onClick={() => closeMut.mutate()}
                  className="h-10 w-full cursor-pointer rounded-xl bg-[#2C1E16] font-bold text-white hover:bg-[#3F2C21] disabled:cursor-not-allowed disabled:opacity-45"
                >
                  {closeMut.isPending ? 'Menutup Shift...' : 'Tutup Shift Sekarang'}
                </button>
              </div>
            </section>
          </div>
        </div>
      )}

      {/* Recent Closed Shifts & Expenses */}
      <div className="grid gap-5 lg:grid-cols-2">
        <section className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4">
          <h2 className="text-xs font-bold uppercase tracking-wider text-[#756458]">
            Riwayat Shift Tertutup
          </h2>
          <div className="mt-3 space-y-2 text-xs">
            {(shiftQuery.data?.recent_shifts ?? []).length === 0 ? (
              <p className="py-4 text-center text-[#756458]">Belum ada shift yang ditutup.</p>
            ) : (
              (shiftQuery.data?.recent_shifts ?? []).map((sh) => (
                <div
                  key={sh.id}
                  className="flex items-center justify-between rounded-xl border border-[#EFE7DC] bg-[#FAF7F2] px-3.5 py-2.5"
                >
                  <div>
                    <p className="font-num font-bold text-[#2C1E16]">{sh.shift_number}</p>
                    <p className="text-[11px] text-[#756458]">
                      Seharusnya {formatRupiah(sh.expected_cash)} • Fisik{' '}
                      {formatRupiah(sh.actual_cash ?? 0)}
                    </p>
                  </div>
                  <span
                    className={`font-num font-bold ${
                      (sh.variance_amount ?? 0) === 0 ? 'text-[#1D5B3E]' : 'text-[#B42318]'
                    }`}
                  >
                    Selisih: {formatRupiah(sh.variance_amount ?? 0)}
                  </span>
                </div>
              ))
            )}
          </div>
        </section>

        <section className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4">
          <h2 className="text-xs font-bold uppercase tracking-wider text-[#756458]">
            Pengeluaran Terbaru
          </h2>
          <div className="mt-3 space-y-2 text-xs">
            {(expQuery.data ?? []).length === 0 ? (
              <p className="py-4 text-center text-[#756458]">Belum ada pengeluaran tercatat.</p>
            ) : (
              (expQuery.data ?? []).slice(0, 8).map((ex) => (
                <div
                  key={ex.id}
                  className="flex items-center justify-between rounded-xl border border-[#EFE7DC] bg-[#FAF7F2] px-3.5 py-2.5"
                >
                  <div>
                    <p className="font-bold text-[#2C1E16]">{ex.description}</p>
                    <p className="text-[11px] text-[#756458]">
                      {ex.category} • {ex.expense_date} • {ex.recorded_by_name}
                    </p>
                  </div>
                  <span className="font-num font-bold text-[#B42318]">
                    -{formatRupiah(ex.amount)}
                  </span>
                </div>
              ))
            )}
          </div>
        </section>
      </div>
    </main>
  );
}
