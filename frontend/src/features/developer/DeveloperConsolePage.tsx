import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import QRCode from 'qrcode';
import { Download, Grid2X2, KeyRound, PackagePlus, QrCode, Terminal, Trash2, UserPlus, UtensilsCrossed } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { MenuCatalogResponse, TableInfo } from '@/shared/types/api';
import { formatRupiah } from '@/shared/utils/format';
import { StaffShell } from '@/shared/ui/StaffShell';

interface StaffAccount {
  id: string;
  username: string;
  full_name: string;
  role_code: string;
  role_name: string;
  is_active: boolean;
}

interface TableQRResult {
  table_id: string;
  code: string;
  name: string;
  raw_token: string;
}

export function DeveloperConsolePage() {
  return (
    <StaffShell allowedRoles={['DEVELOPER']}>
      {() => <DevConsoleContent />}
    </StaffShell>
  );
}

function DevConsoleContent() {
  const queryClient = useQueryClient();
  const [tab, setTab] = useState<'STAFF' | 'TABLES' | 'MENUS' | 'INGREDIENTS'>('STAFF');
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // Staff form
  const [stUser, setStUser] = useState('');
  const [stName, setStName] = useState('');
  const [stPass, setStPass] = useState('');
  const [stRole, setStRole] = useState<'CASHIER' | 'KITCHEN' | 'OWNER' | 'DEVELOPER'>('CASHIER');
  const [resetPassMap, setResetPassMap] = useState<Record<string, string>>({});

  // Table & QR form
  const [tbCode, setTbCode] = useState('');
  const [tbName, setTbName] = useState('');
  const [tbCap, setTbCap] = useState('4');
  const [latestQR, setLatestQR] = useState<TableQRResult | null>(null);
  const [qrImg, setQrImg] = useState('');

  // Menu & Category form
  const [catName, setCatName] = useState('');
  const [catSlug, setCatSlug] = useState('');
  const [mCatId, setMCatId] = useState('');
  const [mSku, setMSku] = useState('');
  const [mName, setMName] = useState('');
  const [mDesc, setMDesc] = useState('');
  const [mPrice, setMPrice] = useState('');
  const [mPrep, setMPrep] = useState('5');

  // Ingredient form
  const [ingCode, setIngCode] = useState('');
  const [ingName, setIngName] = useState('');
  const [ingUnit, setIngUnit] = useState<'gram' | 'ml' | 'pcs'>('gram');
  const [ingInit, setIngInit] = useState('0');
  const [ingMin, setIngMin] = useState('100');
  const [ingCost, setIngCost] = useState('0');

  const staffQuery = useQuery({
    queryKey: ['dev-staff'],
    queryFn: () => apiRequest<StaffAccount[]>('/api/v1/dev/staff'),
    enabled: tab === 'STAFF',
  });

  const tablesQuery = useQuery({
    queryKey: ['staff-tables'],
    queryFn: () => apiRequest<TableInfo[]>('/api/v1/tables'),
    enabled: tab === 'TABLES',
  });

  const menuQuery = useQuery({
    queryKey: ['public-menu'],
    queryFn: () => apiRequest<MenuCatalogResponse>('/api/v1/public/menu'),
    enabled: tab === 'MENUS',
  });

  useEffect(() => {
    if (!latestQR) {
      setQrImg('');
      return;
    }
    const url = `${window.location.origin}/order/${latestQR.raw_token}`;
    QRCode.toDataURL(url, { width: 260, margin: 2, color: { dark: '#2C1E16', light: '#FFFDF9' } })
      .then(setQrImg)
      .catch(() => {});
  }, [latestQR]);

  const createStaffMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/dev/staff', {
        method: 'POST',
        body: JSON.stringify({
          username: stUser,
          full_name: stName,
          password: stPass,
          role_code: stRole,
        }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: `Akun staf '${stUser}' (${stRole}) berhasil dibuat.` });
      setStUser('');
      setStName('');
      setStPass('');
      queryClient.invalidateQueries({ queryKey: ['dev-staff'] });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal membuat akun.' }),
  });

  const updateStaffMut = useMutation({
    mutationFn: ({ id, is_active, new_password }: { id: string; is_active?: boolean; new_password?: string }) =>
      apiRequest(`/api/v1/dev/staff/${id}`, {
        method: 'PATCH',
        body: JSON.stringify({ is_active, new_password }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Akun staf berhasil diperbarui.' });
      setResetPassMap({});
      queryClient.invalidateQueries({ queryKey: ['dev-staff'] });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal update akun.' }),
  });

  const createTableMut = useMutation({
    mutationFn: () =>
      apiRequest<TableQRResult>('/api/v1/dev/tables', {
        method: 'POST',
        body: JSON.stringify({ code: tbCode, name: tbName, capacity: Number(tbCap || 4) }),
      }),
    onSuccess: (res) => {
      setLatestQR(res);
      setFeedback({ type: 'ok', text: `Meja ${res.code} & QR token baru berhasil dibuat.` });
      setTbCode('');
      setTbName('');
      queryClient.invalidateQueries({ queryKey: ['staff-tables'] });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal tambah meja.' }),
  });

  const rotateQrMut = useMutation({
    mutationFn: (tableId: string) =>
      apiRequest<TableQRResult>(`/api/v1/dev/tables/${tableId}/rotate-qr`, { method: 'POST' }),
    onSuccess: (res) => {
      setLatestQR(res);
      setFeedback({ type: 'ok', text: `QR token meja ${res.code} dirotasi. QR lama otomatis dicabut.` });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal rotasi QR.' }),
  });

  const createCatMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/dev/categories', {
        method: 'POST',
        body: JSON.stringify({ name: catName, slug: catSlug, sort_order: 10 }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: `Kategori '${catName}' ditambahkan.` });
      setCatName('');
      setCatSlug('');
      queryClient.invalidateQueries({ queryKey: ['public-menu'] });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal tambah kategori.' }),
  });

  const createMenuMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/dev/menus', {
        method: 'POST',
        body: JSON.stringify({
          category_id: mCatId,
          sku: mSku,
          name: mName,
          description: mDesc,
          base_price: Number(mPrice || 0),
          prep_time_minutes: Number(mPrep || 5),
        }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: `Menu '${mName}' berhasil ditambahkan ke katalog.` });
      setMSku('');
      setMName('');
      setMDesc('');
      setMPrice('');
      queryClient.invalidateQueries({ queryKey: ['public-menu'] });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal tambah menu.' }),
  });

  const deactivateMenuMut = useMutation({
    mutationFn: (id: string) => apiRequest(`/api/v1/dev/menus/${id}`, { method: 'DELETE' }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Menu dinonaktifkan (histori transaksi tetap utuh).' });
      queryClient.invalidateQueries({ queryKey: ['public-menu'] });
    },
  });

  const createIngMut = useMutation({
    mutationFn: () =>
      apiRequest('/api/v1/dev/ingredients', {
        method: 'POST',
        body: JSON.stringify({
          code: ingCode,
          name: ingName,
          base_unit: ingUnit,
          initial_qty: Number(ingInit || 0),
          min_stock_qty: Number(ingMin || 0),
          unit_cost: Number(ingCost || 0),
        }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: `Bahan baku '${ingName}' berhasil ditambahkan.` });
      setIngCode('');
      setIngName('');
      queryClient.invalidateQueries({ queryKey: ['inv-ingredients'] });
    },
    onError: (e) =>
      setFeedback({ type: 'err', text: e instanceof ApiError ? e.message : 'Gagal tambah bahan.' }),
  });

  return (
    <main className="mx-auto max-w-7xl space-y-5 px-4 py-5 sm:px-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-[#2C1E16] text-[#F5D08A]">
            <Terminal className="h-5 w-5" />
          </div>
          <div>
            <h1 className="text-lg font-extrabold tracking-tight text-[#2C1E16]">
              Developer Superadmin Console
            </h1>
            <p className="text-xs text-[#756458]">
              Area eksklusif Developer untuk kelola akun staf, meja/QR, menu baru & master bahan baku.
            </p>
          </div>
        </div>

        <div className="flex flex-wrap gap-1.5 rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] p-1">
          {(
            [
              ['STAFF', 'Akun Staf', UserPlus],
              ['TABLES', 'Meja & QR', Grid2X2],
              ['MENUS', 'Menu & Kategori', UtensilsCrossed],
              ['INGREDIENTS', 'Bahan Baku', PackagePlus],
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

      {/* TAB 1: STAFF ACCOUNTS */}
      {tab === 'STAFF' && (
        <div className="grid gap-5 lg:grid-cols-12">
          <section className="h-fit rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5 text-xs lg:col-span-4">
            <h2 className="text-sm font-extrabold text-[#2C1E16]">Tambah Akun Staf Baru</h2>
            <div className="mt-4 space-y-3">
              <input
                type="text"
                value={stUser}
                onChange={(e) => setStUser(e.target.value)}
                placeholder="Username (mis. kasir2)"
                className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
              />
              <input
                type="text"
                value={stName}
                onChange={(e) => setStName(e.target.value)}
                placeholder="Nama lengkap"
                className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
              />
              <input
                type="password"
                value={stPass}
                onChange={(e) => setStPass(e.target.value)}
                placeholder="Password (min. 6 karakter)"
                className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
              />
              <select
                value={stRole}
                onChange={(e) => setStRole(e.target.value as typeof stRole)}
                className="h-10 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold"
              >
                <option value="CASHIER">CASHIER (Kasir / Waiter)</option>
                <option value="KITCHEN">KITCHEN (Dapur / Inventory)</option>
                <option value="OWNER">OWNER (Pemilik Outlet)</option>
                <option value="DEVELOPER">DEVELOPER (Superadmin)</option>
              </select>
              <button
                type="button"
                disabled={!stUser || !stName || stPass.length < 6 || createStaffMut.isPending}
                onClick={() => createStaffMut.mutate()}
                className="h-10 w-full cursor-pointer rounded-xl bg-[#B8502C] font-bold text-white disabled:opacity-45"
              >
                Buat Akun
              </button>
            </div>
          </section>

          <section className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] lg:col-span-8">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
                <tr>
                  <th className="px-4 py-3">Akun</th>
                  <th className="px-4 py-3">Role</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-4 py-3">Reset Password</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EFE7DC]">
                {(staffQuery.data ?? []).map((u) => (
                  <tr key={u.id}>
                    <td className="px-4 py-3">
                      <p className="font-bold text-[#2C1E16]">{u.full_name}</p>
                      <p className="font-num text-[11px] text-[#756458]">@{u.username}</p>
                    </td>
                    <td className="px-4 py-3">
                      <span className="rounded bg-[#F1E8DC] px-2 py-0.5 text-[10px] font-bold text-[#5C3D2E]">
                        {u.role_code}
                      </span>
                    </td>
                    <td className="px-4 py-3">
                      <button
                        type="button"
                        onClick={() => updateStaffMut.mutate({ id: u.id, is_active: !u.is_active })}
                        className={`cursor-pointer rounded-full px-2.5 py-0.5 text-[10px] font-bold ${
                          u.is_active
                            ? 'bg-[#E6F4EC] text-[#1D5B3E]'
                            : 'bg-[#FEE2E2] text-[#991B1B]'
                        }`}
                      >
                        {u.is_active ? 'Aktif' : 'Nonaktif'}
                      </button>
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-1.5">
                        <input
                          type="password"
                          value={resetPassMap[u.id] ?? ''}
                          onChange={(e) =>
                            setResetPassMap((p) => ({ ...p, [u.id]: e.target.value }))
                          }
                          placeholder="Password baru"
                          className="h-8 w-32 rounded-lg border border-[#D8C9B6] px-2 text-[11px]"
                        />
                        <button
                          type="button"
                          disabled={(resetPassMap[u.id] ?? '').length < 6}
                          onClick={() =>
                            updateStaffMut.mutate({ id: u.id, new_password: resetPassMap[u.id] })
                          }
                          className="inline-flex h-8 cursor-pointer items-center gap-1 rounded-lg bg-[#2C1E16] px-2.5 text-[11px] font-bold text-white disabled:opacity-40"
                        >
                          <KeyRound className="h-3 w-3" />
                          Reset
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        </div>
      )}

      {/* TAB 2: TABLES & QR */}
      {tab === 'TABLES' && (
        <div className="grid gap-5 lg:grid-cols-12">
          <section className="space-y-4 lg:col-span-4">
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5 text-xs">
              <h2 className="text-sm font-extrabold text-[#2C1E16]">Tambah Meja & QR Baru</h2>
              <div className="mt-4 space-y-3">
                <input
                  type="text"
                  value={tbCode}
                  onChange={(e) => setTbCode(e.target.value)}
                  placeholder="Kode meja (mis. T09)"
                  className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 uppercase"
                />
                <input
                  type="text"
                  value={tbName}
                  onChange={(e) => setTbName(e.target.value)}
                  placeholder="Nama meja (mis. Meja 09 Rooftop)"
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
                />
                <input
                  type="number"
                  min={1}
                  max={30}
                  value={tbCap}
                  onChange={(e) => setTbCap(e.target.value)}
                  placeholder="Kapasitas kursi"
                  className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3 font-bold"
                />
                <button
                  type="button"
                  disabled={!tbCode || !tbName || createTableMut.isPending}
                  onClick={() => createTableMut.mutate()}
                  className="h-10 w-full cursor-pointer rounded-xl bg-[#B8502C] font-bold text-white disabled:opacity-45"
                >
                  Buat Meja & Generate QR
                </button>
              </div>
            </div>

            {latestQR && qrImg && (
              <div className="rounded-2xl border border-[#D9A78B] bg-[#FDF2EC] p-5 text-center text-xs">
                <p className="font-bold text-[#B8502C]">QR Baru Siap Cetak ({latestQR.code})</p>
                <p className="text-[#5C3D2E]">{latestQR.name}</p>
                <img
                  src={qrImg}
                  alt={`QR ${latestQR.code}`}
                  className="mx-auto mt-3 h-48 w-48 rounded-xl border border-[#E4D8C8] bg-white p-2"
                />
                <p className="font-num mt-2 break-all text-[10px] text-[#756458]">
                  Token: {latestQR.raw_token}
                </p>
                <a
                  href={qrImg}
                  download={`QR-${latestQR.code}.png`}
                  className="mt-3 inline-flex h-9 items-center gap-1.5 rounded-xl bg-[#2C1E16] px-4 font-bold text-white"
                >
                  <Download className="h-3.5 w-3.5" />
                  Unduh PNG QR
                </a>
              </div>
            )}
          </section>

          <section className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] lg:col-span-8">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
                <tr>
                  <th className="px-4 py-3">Kode</th>
                  <th className="px-4 py-3">Nama Meja</th>
                  <th className="px-4 py-3">Kapasitas</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-4 py-3 text-right">QR Token</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EFE7DC]">
                {(tablesQuery.data ?? []).map((t) => (
                  <tr key={t.id}>
                    <td className="font-num px-4 py-3 font-extrabold text-[#2C1E16]">{t.code}</td>
                    <td className="px-4 py-3 font-semibold">{t.name}</td>
                    <td className="font-num px-4 py-3">{t.capacity} org</td>
                    <td className="px-4 py-3 text-[#5C3D2E]">{t.status}</td>
                    <td className="px-4 py-3 text-right">
                      <button
                        type="button"
                        onClick={() => rotateQrMut.mutate(t.id)}
                        className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-2.5 py-1 text-[11px] font-bold text-[#2C1E16] hover:bg-[#F1E8DC]"
                      >
                        <QrCode className="h-3 w-3" />
                        Rotasi QR
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        </div>
      )}

      {/* TAB 3: MENUS & CATEGORIES */}
      {tab === 'MENUS' && (
        <div className="grid gap-5 lg:grid-cols-12">
          <section className="space-y-4 lg:col-span-4">
            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5 text-xs">
              <h2 className="text-sm font-extrabold text-[#2C1E16]">Tambah Menu Baru</h2>
              <div className="mt-3 space-y-2.5">
                <select
                  value={mCatId}
                  onChange={(e) => setMCatId(e.target.value)}
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-semibold"
                >
                  <option value="">-- Pilih Kategori --</option>
                  {(menuQuery.data?.categories ?? []).map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
                <div className="grid grid-cols-2 gap-2">
                  <input
                    type="text"
                    value={mSku}
                    onChange={(e) => setMSku(e.target.value)}
                    placeholder="SKU (mis. KP-05)"
                    className="font-num h-10 rounded-xl border border-[#D8C9B6] px-3 uppercase"
                  />
                  <input
                    type="number"
                    min={0}
                    value={mPrice}
                    onChange={(e) => setMPrice(e.target.value)}
                    placeholder="Harga Rp"
                    className="font-num h-10 rounded-xl border border-[#D8C9B6] px-3 font-bold"
                  />
                </div>
                <input
                  type="text"
                  value={mName}
                  onChange={(e) => setMName(e.target.value)}
                  placeholder="Nama menu"
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
                />
                <input
                  type="text"
                  value={mDesc}
                  onChange={(e) => setMDesc(e.target.value)}
                  placeholder="Deskripsi singkat"
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
                />
                <input
                  type="number"
                  min={1}
                  value={mPrep}
                  onChange={(e) => setMPrep(e.target.value)}
                  placeholder="Estimasi masak (menit)"
                  className="font-num h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
                />
                <button
                  type="button"
                  disabled={!mCatId || !mSku || !mName || createMenuMut.isPending}
                  onClick={() => createMenuMut.mutate()}
                  className="h-10 w-full cursor-pointer rounded-xl bg-[#B8502C] font-bold text-white disabled:opacity-45"
                >
                  Tambah Menu
                </button>
              </div>
            </div>

            <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5 text-xs">
              <h2 className="text-sm font-extrabold text-[#2C1E16]">Tambah Kategori Baru</h2>
              <div className="mt-3 space-y-2.5">
                <input
                  type="text"
                  value={catName}
                  onChange={(e) => {
                    setCatName(e.target.value);
                    setCatSlug(
                      e.target.value
                        .toLowerCase()
                        .replace(/[^a-z0-9]+/g, '-')
                        .replace(/(^-|-$)/g, ''),
                    );
                  }}
                  placeholder="Nama kategori (mis. Camilan Malam)"
                  className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
                />
                <input
                  type="text"
                  value={catSlug}
                  onChange={(e) => setCatSlug(e.target.value)}
                  placeholder="slug-kategori"
                  className="font-num h-9 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3"
                />
                <button
                  type="button"
                  disabled={!catName || !catSlug || createCatMut.isPending}
                  onClick={() => createCatMut.mutate()}
                  className="h-9 w-full cursor-pointer rounded-xl bg-[#2C1E16] font-bold text-white disabled:opacity-45"
                >
                  Tambah Kategori
                </button>
              </div>
            </div>
          </section>

          <section className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] lg:col-span-8">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
                <tr>
                  <th className="px-4 py-3">SKU</th>
                  <th className="px-4 py-3">Nama Menu</th>
                  <th className="px-4 py-3 text-right">Harga</th>
                  <th className="px-4 py-3 text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EFE7DC]">
                {(menuQuery.data?.menus ?? []).map((m) => (
                  <tr key={m.id}>
                    <td className="font-num px-4 py-3 font-bold text-[#756458]">{m.sku}</td>
                    <td className="px-4 py-3 font-bold text-[#2C1E16]">{m.name}</td>
                    <td className="font-num px-4 py-3 text-right font-semibold">
                      {formatRupiah(m.base_price)}
                    </td>
                    <td className="px-4 py-3 text-right">
                      <button
                        type="button"
                        onClick={() => deactivateMenuMut.mutate(m.id)}
                        className="inline-flex cursor-pointer items-center gap-1 rounded-lg border border-[#FCA5A5] bg-[#FEF2F2] px-2.5 py-1 text-[11px] font-bold text-[#B42318]"
                      >
                        <Trash2 className="h-3 w-3" />
                        Nonaktifkan
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        </div>
      )}

      {/* TAB 4: INGREDIENTS */}
      {tab === 'INGREDIENTS' && (
        <section className="max-w-lg rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-6 text-xs">
          <h2 className="text-sm font-extrabold text-[#2C1E16]">Tambah Master Bahan Baku Baru</h2>
          <div className="mt-4 space-y-3">
            <div className="grid grid-cols-2 gap-2">
              <input
                type="text"
                value={ingCode}
                onChange={(e) => setIngCode(e.target.value)}
                placeholder="Kode (mis. ING-MATCHA)"
                className="font-num h-10 rounded-xl border border-[#D8C9B6] px-3 uppercase"
              />
              <select
                value={ingUnit}
                onChange={(e) => setIngUnit(e.target.value as 'gram' | 'ml' | 'pcs')}
                className="h-10 rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 font-bold"
              >
                <option value="gram">gram</option>
                <option value="ml">ml</option>
                <option value="pcs">pcs</option>
              </select>
            </div>
            <input
              type="text"
              value={ingName}
              onChange={(e) => setIngName(e.target.value)}
              placeholder="Nama bahan (mis. Bubuk Matcha)"
              className="h-10 w-full rounded-xl border border-[#D8C9B6] px-3"
            />
            <div className="grid grid-cols-3 gap-2">
              <input
                type="number"
                min={0}
                value={ingInit}
                onChange={(e) => setIngInit(e.target.value)}
                placeholder="Stok awal"
                className="font-num h-10 rounded-xl border border-[#D8C9B6] px-3"
              />
              <input
                type="number"
                min={0}
                value={ingMin}
                onChange={(e) => setIngMin(e.target.value)}
                placeholder="Stok min"
                className="font-num h-10 rounded-xl border border-[#D8C9B6] px-3"
              />
              <input
                type="number"
                min={0}
                value={ingCost}
                onChange={(e) => setIngCost(e.target.value)}
                placeholder="Biaya/unit"
                className="font-num h-10 rounded-xl border border-[#D8C9B6] px-3"
              />
            </div>
            <button
              type="button"
              disabled={!ingCode || !ingName || createIngMut.isPending}
              onClick={() => createIngMut.mutate()}
              className="h-10 w-full cursor-pointer rounded-xl bg-[#B8502C] font-bold text-white disabled:opacity-45"
            >
              Simpan Bahan Baku
            </button>
          </div>
        </section>
      )}
    </main>
  );
}
