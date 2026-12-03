import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import QRCode from 'qrcode';
import { ArrowRight, ChevronRight, Coffee, MapPin, Phone, QrCode, Receipt, ShieldCheck } from 'lucide-react';
import { apiRequest } from '@/shared/api/client';
import type { StoreSettings } from '@/shared/types/api';
import { formatRupiah, formatTimeWIB } from '@/shared/utils/format';
import { getSavedCustomerOrders } from '@/features/customer/orderHistoryStore';

const PREVIEW_TABLES = [
  { label: 'Meja 01', name: 'Meja 01 (Teras)', token: 'wk-meja-01-a7f9c2e1' },
  { label: 'Meja 02', name: 'Meja 02 (Teras)', token: 'wk-meja-02-b4d8e3f2' },
  { label: 'Meja 03', name: 'Meja 03 (Dalam)', token: 'wk-meja-03-c9a1f5b3' },
];

export function LandingPage() {
  const storeQuery = useQuery({
    queryKey: ['public-store'],
    queryFn: () => apiRequest<StoreSettings>('/api/v1/public/store'),
    staleTime: 60_000,
  });

  const [selectedTable, setSelectedTable] = useState(PREVIEW_TABLES[0]);
  const [qrDataUrl, setQrDataUrl] = useState('');

  const qrHost =
    window.location.origin.includes('localhost') || window.location.origin.includes('127.0.0.1')
      ? 'http://192.168.18.177:5173'
      : window.location.origin;

  useEffect(() => {
    let cancelled = false;
    QRCode.toDataURL(`${qrHost}/order/${selectedTable.token}`, {
      width: 220,
      margin: 2,
      color: { dark: '#2C1E16', light: '#FFFDF9' },
    })
      .then((url) => {
        if (!cancelled) setQrDataUrl(url);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [qrHost, selectedTable]);

  const savedOrders = getSavedCustomerOrders();
  const outletName = storeQuery.data?.outlet_name || 'WarkopOrder';
  const tagline = storeQuery.data?.outlet_tagline || 'Pesan langsung dari meja Anda';
  const address = storeQuery.data?.address || '';
  const phone = storeQuery.data?.phone || '';

  return (
    <div className="mx-auto flex min-h-screen max-w-3xl flex-col justify-center px-5 py-10">
      <main className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-6 sm:p-8">
        {/* Outlet Identity */}
        <div className="flex flex-wrap items-center justify-between gap-4 border-b border-[#EFE7DC] pb-5">
          <div className="flex items-center gap-3.5">
            <div className="flex h-12 w-12 shrink-0 items-center justify-center rounded-xl bg-[#2C1E16] text-[#F1E8DC]">
              <Coffee className="h-6 w-6" />
            </div>
            <div>
              <h1 className="text-2xl font-extrabold tracking-tight text-[#2C1E16]">{outletName}</h1>
              <p className="mt-0.5 text-sm text-[#756458]">{tagline}</p>
            </div>
          </div>

          <Link
            to="/login"
            className="inline-flex h-10 items-center gap-1.5 rounded-xl bg-[#2C1E16] px-4 text-xs font-bold text-white transition-colors hover:bg-[#3F2C21]"
          >
            <ShieldCheck className="h-3.5 w-3.5 text-[#F5D08A]" />
            Masuk Staf
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        </div>

        {(address || phone) && (
          <div className="mt-3.5 flex flex-wrap gap-x-5 gap-y-1 text-xs text-[#5C3D2E]">
            {address && (
              <span className="inline-flex items-center gap-1.5">
                <MapPin className="h-3.5 w-3.5 shrink-0 text-[#B8502C]" />
                {address}
              </span>
            )}
            {phone && (
              <span className="font-num inline-flex items-center gap-1.5">
                <Phone className="h-3.5 w-3.5 shrink-0 text-[#B8502C]" />
                {phone}
              </span>
            )}
          </div>
        )}

        <div className="mt-6 grid gap-5 md:grid-cols-12">
          {/* Left: How to order + Demo accounts + Saved orders */}
          <div className="space-y-4 md:col-span-7">
            <section className="rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-5">
              <div className="flex items-center gap-2 text-sm font-bold text-[#2C1E16]">
                <QrCode className="h-4 w-4 text-[#B8502C]" />
                <span>Cara Memesan dari Meja</span>
              </div>
              <ol className="mt-3.5 space-y-3 text-xs leading-relaxed text-[#5C3D2E]">
                <li className="flex items-start gap-2.5">
                  <span className="font-num flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[#2C1E16] text-[10px] font-bold text-white">
                    1
                  </span>
                  <span>
                    Pindai <strong>kode QR</strong> meja menggunakan kamera HP Anda.
                  </span>
                </li>
                <li className="flex items-start gap-2.5">
                  <span className="font-num flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[#2C1E16] text-[10px] font-bold text-white">
                    2
                  </span>
                  <span>Pilih menu, atur tingkat gula/pedas atau topping, lalu kirim pesanan.</span>
                </li>
                <li className="flex items-start gap-2.5">
                  <span className="font-num flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[#2C1E16] text-[10px] font-bold text-white">
                    3
                  </span>
                  <span>
                    Bayar via <strong>QRIS</strong> atau <strong>Tunai di Kasir</strong>, lalu
                    pantau status pesanan langsung dari HP.
                  </span>
                </li>
              </ol>
            </section>

            {/* Temporary Demo Accounts Card */}
            <section className="rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-4">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2 text-xs font-bold text-[#2C1E16]">
                  <ShieldCheck className="h-4 w-4 text-[#B8502C]" />
                  <span>Akun Demo Staf (Sementara)</span>
                </div>
                <Link
                  to="/login"
                  className="text-[11px] font-bold text-[#B8502C] hover:underline"
                >
                  Ke Login →
                </Link>
              </div>
              <div className="mt-2.5 grid gap-2 sm:grid-cols-3">
                {[
                  { role: 'Owner', user: 'owner', pass: 'owner123' },
                  { role: 'Kasir', user: 'kasir', pass: 'kasir123' },
                  { role: 'Dapur', user: 'dapur', pass: 'dapur123' },
                ].map((acc) => (
                  <div
                    key={acc.user}
                    className="rounded-lg border border-[#E4D8C8] bg-[#FFFDF9] px-3 py-2 text-xs"
                  >
                    <p className="font-bold text-[#2C1E16]">{acc.role}</p>
                    <p className="font-num mt-0.5 text-[11px] text-[#5C3D2E]">
                      {acc.user} / {acc.pass}
                    </p>
                  </div>
                ))}
              </div>
            </section>

            {savedOrders.length > 0 && (
              <section className="rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-4">
                <div className="flex items-center gap-2 text-xs font-bold text-[#2C1E16]">
                  <Receipt className="h-4 w-4 text-[#B8502C]" />
                  <span>Pesanan Terakhir di Perangkat Ini</span>
                </div>
                <div className="mt-2.5 space-y-2">
                  {savedOrders.slice(0, 3).map((ord) => (
                    <Link
                      key={ord.order_token}
                      to={`/track/${encodeURIComponent(ord.order_token)}`}
                      className="flex items-center justify-between gap-2 rounded-lg border border-[#E4D8C8] bg-[#FFFDF9] px-3 py-2 text-xs transition-colors hover:border-[#B8502C]"
                    >
                      <div>
                        <span className="font-num font-bold text-[#2C1E16]">
                          {ord.order_number}
                        </span>
                        <span className="ml-2 text-[#756458]">
                          {ord.table_name} • {formatTimeWIB(ord.created_at)}
                        </span>
                      </div>
                      <span className="font-num inline-flex items-center gap-1 font-bold text-[#B8502C]">
                        {formatRupiah(ord.total_amount)}
                        <ChevronRight className="h-3.5 w-3.5" />
                      </span>
                    </Link>
                  ))}
                </div>
              </section>
            )}
          </div>

          {/* Right: Sample QR Meja Card (Temporary for Demo/Testing) */}
          <section className="flex flex-col items-center justify-between rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-5 text-center md:col-span-5">
            <div className="w-full">
              <p className="text-xs font-bold text-[#2C1E16]">Contoh QR Meja</p>
              <div className="mt-2.5 grid grid-cols-3 gap-1 rounded-lg border border-[#E4D8C8] bg-[#FFFDF9] p-1">
                {PREVIEW_TABLES.map((t) => (
                  <button
                    key={t.token}
                    type="button"
                    onClick={() => setSelectedTable(t)}
                    className={`h-7 cursor-pointer rounded-md text-[11px] font-bold transition-colors ${
                      selectedTable.token === t.token
                        ? 'bg-[#2C1E16] text-white'
                        : 'text-[#5C3D2E] hover:bg-[#F1E8DC]'
                    }`}
                  >
                    {t.label}
                  </button>
                ))}
              </div>
            </div>

            <div className="my-4 rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] p-3">
              {qrDataUrl && (
                <img
                  src={qrDataUrl}
                  alt={`QR ${selectedTable.name}`}
                  className="h-44 w-44"
                />
              )}
            </div>

            <div className="w-full space-y-2">
              <div>
                <p className="text-xs font-bold text-[#2C1E16]">{selectedTable.name}</p>
                <p className="mt-0.5 text-[11px] text-[#756458]">
                  Scan pakai kamera HP atau buka langsung
                </p>
              </div>
              <Link
                to={`/order/${selectedTable.token}`}
                className="inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] px-3 text-xs font-bold text-[#2C1E16] transition-colors hover:border-[#B8502C] hover:text-[#B8502C]"
              >
                Buka Menu {selectedTable.label}
                <ArrowRight className="h-3.5 w-3.5" />
              </Link>
            </div>
          </section>
        </div>
      </main>
    </div>
  );
}
