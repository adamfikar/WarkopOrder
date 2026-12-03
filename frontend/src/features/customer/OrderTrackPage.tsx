import { useEffect, useRef, useState } from 'react';
import { Link, useLocation, useParams } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, CheckCircle2, Clock, Loader2, QrCode, RefreshCw } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { OrderView } from '@/shared/types/api';
import {
  formatRupiah,
  formatTimeWIB,
  ORDER_STATUS_META,
  PAYMENT_STATUS_META,
} from '@/shared/utils/format';
import { QRCodeCard } from '@/shared/ui/QRCodeCard';
import { saveCustomerOrder } from './orderHistoryStore';

interface PaymentAttemptView {
  id: string;
  merchant_order_id: string;
  requested_amount: number;
  provider_reference: string;
  qr_string: string;
  payment_url: string;
  status: string;
  expires_at: string;
}

interface OrderPaymentSummary {
  order_id: string;
  total_amount: number;
  paid_amount: number;
  remaining_amount: number;
  duitku_env: string;
  mock_mode: boolean;
  attempts: PaymentAttemptView[];
}

const STEPS = [
  { key: 'WAITING_PAYMENT', label: 'Bayar' },
  { key: 'NEW', label: 'Antrean' },
  { key: 'COOKING', label: 'Dimasak' },
  { key: 'READY', label: 'Siap' },
  { key: 'SERVED', label: 'Disajikan' },
] as const;

export function OrderTrackPage() {
  const { orderToken = '' } = useParams<{ orderToken: string }>();
  const location = useLocation();
  const rawInitial = (location.state as { initialOrder?: OrderView } | null)?.initialOrder;
  const initialOrder =
    rawInitial && rawInitial.order_token === orderToken ? rawInitial : undefined;
  const queryClient = useQueryClient();
  const lastQRToken = sessionStorage.getItem('warkop_last_qr_token');
  const autoRequestedRef = useRef(false);
  const [manualRefreshing, setManualRefreshing] = useState(false);
  const [lastUpdatedLabel, setLastUpdatedLabel] = useState('');

  const query = useQuery({
    queryKey: ['track-order', orderToken],
    queryFn: () =>
      apiRequest<OrderView>(`/api/v1/public/orders/track/${encodeURIComponent(orderToken)}`),
    initialData: initialOrder,
    initialDataUpdatedAt: 0,
    staleTime: 0,
    refetchOnMount: 'always',
    refetchInterval: 6000,
    enabled: Boolean(orderToken),
  });

  const payQuery = useQuery({
    queryKey: ['track-order-payments', orderToken],
    queryFn: () =>
      apiRequest<OrderPaymentSummary>(
        `/api/v1/public/orders/track/${encodeURIComponent(orderToken)}/payments`,
      ),
    staleTime: 0,
    refetchOnMount: 'always',
    refetchInterval: 6000,
    enabled: Boolean(orderToken) && query.isSuccess,
  });

  const createQrisMut = useMutation({
    mutationFn: () =>
      apiRequest<PaymentAttemptView>(
        `/api/v1/public/orders/track/${encodeURIComponent(orderToken)}/qris`,
        { method: 'POST' },
      ),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['track-order-payments', orderToken] });
    },
  });

  // Ensure this order is persisted in localStorage so customer can reopen it anytime
  useEffect(() => {
    if (query.data && orderToken) {
      saveCustomerOrder({
        order_token: orderToken,
        order_number: query.data.order_number,
        table_code: query.data.table_code || 'TAKEAWAY',
        table_name: query.data.table_name || 'Takeaway',
        total_amount: query.data.total_amount,
        created_at: query.data.created_at,
      });
    }
  }, [query.data, orderToken]);

  // Auto-request QRIS attempt once when customer lands on an unpaid/partially-paid QRIS order
  useEffect(() => {
    const canPayQris =
      query.data &&
      query.data.payment_method === 'QRIS' &&
      (query.data.payment_status === 'UNPAID' || query.data.payment_status === 'PARTIALLY_PAID') &&
      query.data.status !== 'CANCELLED';

    if (!autoRequestedRef.current && canPayQris && payQuery.data) {
      const hasPending = payQuery.data.attempts.some((a) => a.status === 'PENDING');
      if (!hasPending) {
        autoRequestedRef.current = true;
        createQrisMut.mutate();
      }
    }
  }, [query.data, payQuery.data, createQrisMut]);

  if (query.isPending && !query.isError) {
    return (
      <div className="mx-auto flex min-h-screen max-w-xl flex-col items-center justify-center gap-2.5 px-6">
        <Loader2 className="h-6 w-6 animate-spin text-[#B8502C]" />
        <p className="text-sm text-[#756458]">Memuat status pesanan...</p>
      </div>
    );
  }

  if (query.isError || !query.data) {
    const isNotFound = query.error instanceof ApiError && query.error.status === 404;
    const msg =
      query.error instanceof ApiError
        ? query.error.message
        : 'Gagal terhubung ke server. Periksa koneksi internet lalu coba lagi.';
    return (
      <div className="mx-auto flex min-h-screen max-w-md flex-col items-center justify-center px-6 text-center">
        <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-6">
          <h1 className="text-lg font-bold text-[#2C1E16]">
            {isNotFound ? 'Pesanan Tidak Ditemukan' : 'Gagal Memuat Pesanan'}
          </h1>
          <p className="mt-2 text-sm text-[#756458]">{msg}</p>
          <button
            type="button"
            disabled={query.isFetching}
            onClick={() => query.refetch()}
            className="mt-4 inline-flex cursor-pointer items-center justify-center gap-1.5 rounded-xl bg-[#B8502C] px-4 py-2 text-xs font-bold text-white hover:bg-[#9A3F20] disabled:opacity-60"
          >
            {query.isFetching && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            {query.isFetching ? 'Memuat...' : 'Coba Lagi'}
          </button>
        </div>
      </div>
    );
  }

  const order = query.data;
  const statusMeta = ORDER_STATUS_META[order.status] ?? ORDER_STATUS_META.NEW;
  const payMeta = PAYMENT_STATUS_META[order.payment_status] ?? PAYMENT_STATUS_META.UNPAID;
  const activeStepIdx = STEPS.findIndex((s) => s.key === order.status);
  const pendingAttempt = payQuery.data?.attempts.find((a) => a.status === 'PENDING');

  return (
    <div className="mx-auto min-h-screen max-w-xl bg-[#FAF7F2] px-5 py-6 pb-16">
      {/* Top Bar */}
      <div className="flex items-center justify-between gap-2">
        {lastQRToken ? (
          <Link
            to={`/order/${encodeURIComponent(lastQRToken)}`}
            className="inline-flex items-center gap-1.5 text-xs font-bold text-[#5C3D2E] hover:text-[#2C1E16]"
          >
            <ArrowLeft className="h-4 w-4" />
            Pesan Tambahan
          </Link>
        ) : (
          <span className="text-xs font-bold uppercase tracking-wider text-[#B8502C]">
            WarkopOrder
          </span>
        )}

        <div className="flex items-center gap-2">
          {lastUpdatedLabel && (
            <span className="font-num text-[11px] text-[#8C7A6B]">
              Diperbarui {lastUpdatedLabel}
            </span>
          )}
          <button
            type="button"
            disabled={manualRefreshing}
            onClick={async () => {
              setManualRefreshing(true);
              try {
                await Promise.all([query.refetch(), payQuery.refetch()]);
                setLastUpdatedLabel(
                  new Intl.DateTimeFormat('id-ID', {
                    hour: '2-digit',
                    minute: '2-digit',
                    second: '2-digit',
                  }).format(new Date()),
                );
              } finally {
                setManualRefreshing(false);
              }
            }}
            className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] px-2.5 py-1.5 text-xs font-semibold text-[#5C3D2E] transition-colors hover:bg-[#F1E8DC] active:scale-[0.98] disabled:opacity-60"
          >
            <RefreshCw
              className={`h-3.5 w-3.5 ${manualRefreshing || query.isFetching ? 'animate-spin' : ''}`}
            />
            {manualRefreshing ? 'Memuat...' : 'Perbarui'}
          </button>
        </div>
      </div>

      {/* Main Status Card */}
      <section className="mt-4 rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5">
        <div className="flex flex-wrap items-start justify-between gap-2">
          <div>
            <p className="text-[11px] font-bold uppercase tracking-wider text-[#756458]">
              Nomor Pesanan
            </p>
            <h1 className="font-num mt-0.5 text-2xl font-bold tracking-tight text-[#2C1E16]">
              {order.order_number}
            </h1>
            <p className="mt-1 text-xs text-[#756458]">
              {order.order_type === 'DINE_IN'
                ? order.table_name || 'Makan di Tempat'
                : 'Bungkus (Takeaway)'}{' '}
              • {formatTimeWIB(order.created_at)} WIB
            </p>
          </div>
          <div className="flex flex-col items-end gap-1.5">
            <span
              className={`rounded-full border px-2.5 py-1 text-[11px] font-bold ${statusMeta.badgeClass}`}
            >
              {statusMeta.label}
            </span>
            <span
              className={`rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${payMeta.badgeClass}`}
            >
              {order.payment_method} • {payMeta.label}
            </span>
          </div>
        </div>

        <p className="mt-3 text-sm text-[#5C3D2E]">{statusMeta.description}</p>

        {/* Progress Bar */}
        {order.status !== 'CANCELLED' && (
          <div className="mt-5 grid grid-cols-5 gap-1.5">
            {STEPS.map((step, idx) => {
              const reached = activeStepIdx >= idx;
              return (
                <div key={step.key} className="space-y-1.5">
                  <div
                    className={`h-1.5 rounded-full ${
                      reached ? 'bg-[#B8502C]' : 'bg-[#EAE0D3]'
                    }`}
                  />
                  <p
                    className={`text-center text-[10px] font-bold ${
                      reached ? 'text-[#2C1E16]' : 'text-[#A09083]'
                    }`}
                  >
                    {step.label}
                  </p>
                </div>
              );
            })}
          </div>
        )}

        {/* Review / Late Payment Guard Notice — blocks re-generating QRIS to prevent double payment */}
        {order.payment_status === 'REQUIRES_REVIEW' && (
          <div className="mt-5 rounded-xl border border-[#FCA5A5] bg-[#FEF2F2] p-4 text-xs leading-relaxed text-[#991B1B]">
            <p className="font-bold">Pembayaran Sedang Ditinjau Kasir</p>
            <p className="mt-1">
              Pembayaran untuk pesanan <span className="font-num font-bold">{order.order_number}</span>{' '}
              memerlukan pengecekan kasir (misalnya pembayaran masuk setelah batas waktu). Mohon{' '}
              <strong>tidak melakukan pembayaran ulang</strong> dan silakan konfirmasi ke kasir.
            </p>
          </div>
        )}

        {/* Dynamic QRIS Section */}
        {order.payment_method === 'QRIS' &&
          (order.payment_status === 'UNPAID' || order.payment_status === 'PARTIALLY_PAID') &&
          order.status !== 'CANCELLED' && (
            <div className="mt-5">
              {pendingAttempt ? (
                <QRCodeCard
                  qrString={pendingAttempt.qr_string}
                  paymentUrl={pendingAttempt.payment_url}
                  amount={pendingAttempt.requested_amount}
                  expiresAt={pendingAttempt.expires_at}
                  reference={pendingAttempt.provider_reference}
                  duitkuEnv={payQuery.data?.duitku_env}
                  mockMode={payQuery.data?.mock_mode}
                  refreshing={query.isFetching || payQuery.isFetching}
                  regenerating={createQrisMut.isPending}
                  onRefreshStatus={() => {
                    query.refetch();
                    payQuery.refetch();
                  }}
                  onRegenerate={() => createQrisMut.mutate()}
                />
              ) : (
                <div className="rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] p-4 text-center">
                  <QrCode className="mx-auto h-6 w-6 text-[#B8502C]" />
                  <p className="mt-2 text-xs text-[#5C3D2E]">
                    {createQrisMut.isPending
                      ? 'Menyiapkan kode QRIS dari Duitku...'
                      : 'Klik tombol di bawah untuk membuat kode QRIS pembayaran.'}
                  </p>
                  {createQrisMut.isError && (
                    <p className="mt-2 text-xs font-semibold text-[#B42318]">
                      {createQrisMut.error instanceof ApiError
                        ? createQrisMut.error.message
                        : 'Gagal membuat QRIS.'}
                    </p>
                  )}
                  <button
                    type="button"
                    disabled={createQrisMut.isPending}
                    onClick={() => createQrisMut.mutate()}
                    className="mt-3 inline-flex h-10 cursor-pointer items-center justify-center gap-1.5 rounded-xl bg-[#B8502C] px-4 text-xs font-bold text-white hover:bg-[#9A3F20] disabled:opacity-50"
                  >
                    {createQrisMut.isPending && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
                    {createQrisMut.isPending ? 'Menyiapkan QRIS...' : 'Tampilkan QRIS'}
                  </button>
                </div>
              )}
            </div>
          )}

        {/* Cash Payment Instruction Box */}
        {order.payment_method === 'CASH' &&
          order.payment_status !== 'PAID' &&
          order.status !== 'CANCELLED' && (
            <div className="mt-5 rounded-xl border border-[#F5D08A] bg-[#FEF3C7]/60 p-4">
              <div className="flex items-start gap-3">
                <Clock className="mt-0.5 h-5 w-5 shrink-0 text-[#92400E]" />
                <div className="text-xs leading-relaxed text-[#78350F]">
                  <p className="font-bold">Bayar Tunai di Kasir</p>
                  <p className="mt-1">
                    Sebutkan nomor pesanan{' '}
                    <span className="font-num font-bold">{order.order_number}</span> di kasir dengan
                    nominal{' '}
                    <span className="font-num font-bold">
                      {formatRupiah(payQuery.data?.remaining_amount ?? order.total_amount)}
                    </span>
                    .
                  </p>
                </div>
              </div>
            </div>
          )}

        {order.status === 'SERVED' && (
          <div className="mt-5 flex items-center gap-2 rounded-xl border border-[#A7D7BC] bg-[#E6F4EC] p-3 text-xs font-semibold text-[#1D5B3E]">
            <CheckCircle2 className="h-4 w-4 shrink-0" />
            <span>Semua item pesanan telah disajikan. Terima kasih!</span>
          </div>
        )}
      </section>

      {/* Receipt Detail Card */}
      <section className="mt-4 rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-5">
        <h2 className="text-xs font-bold uppercase tracking-wider text-[#756458]">
          Rincian Pesanan
        </h2>

        <ul className="mt-3 divide-y divide-[#EFE7DC]">
          {order.items.map((item) => (
            <li key={item.id} className="flex items-start justify-between gap-3 py-3">
              <div>
                <p className="text-sm font-bold text-[#2C1E16]">
                  <span className="font-num mr-1.5 text-[#B8502C]">{item.quantity}x</span>
                  {item.menu_name}
                </p>
                {item.modifiers.length > 0 && (
                  <p className="mt-0.5 text-xs text-[#756458]">
                    {item.modifiers.map((m) => m.option_name).join(', ')}
                  </p>
                )}
                {item.item_note && (
                  <p className="mt-0.5 text-xs italic text-[#8B6F5C]">"{item.item_note}"</p>
                )}
              </div>
              <span className="font-num shrink-0 text-sm font-semibold text-[#2C1E16]">
                {formatRupiah(item.final_amount)}
              </span>
            </li>
          ))}
        </ul>

        <div className="receipt-divider my-3" />

        <div className="space-y-1.5 text-sm">
          <div className="flex justify-between text-[#5C3D2E]">
            <span>Subtotal</span>
            <span className="font-num">{formatRupiah(order.subtotal_amount)}</span>
          </div>
          {order.service_charge_amount > 0 && (
            <div className="flex justify-between text-[#5C3D2E]">
              <span>Service Charge ({order.service_charge_percent}%)</span>
              <span className="font-num">{formatRupiah(order.service_charge_amount)}</span>
            </div>
          )}
          {order.tax_amount > 0 && (
            <div className="flex justify-between text-[#5C3D2E]">
              <span>Pajak ({order.tax_rate_percent}%)</span>
              <span className="font-num">{formatRupiah(order.tax_amount)}</span>
            </div>
          )}
          {order.packaging_fee_amount > 0 && (
            <div className="flex justify-between text-[#5C3D2E]">
              <span>Biaya Kemasan</span>
              <span className="font-num">{formatRupiah(order.packaging_fee_amount)}</span>
            </div>
          )}
          <div className="receipt-divider my-2" />
          <div className="flex justify-between text-base font-extrabold text-[#2C1E16]">
            <span>Total</span>
            <span className="font-num">{formatRupiah(order.total_amount)}</span>
          </div>
          {payQuery.data && payQuery.data.paid_amount > 0 && payQuery.data.remaining_amount > 0 && (
            <div className="mt-2 rounded-lg bg-[#FAF7F2] px-3 py-2 text-xs">
              <div className="flex justify-between text-[#1D5B3E]">
                <span>Sudah Terbayar</span>
                <span className="font-num font-bold">{formatRupiah(payQuery.data.paid_amount)}</span>
              </div>
              <div className="mt-1 flex justify-between text-[#B8502C]">
                <span>Sisa Tagihan</span>
                <span className="font-num font-bold">
                  {formatRupiah(payQuery.data.remaining_amount)}
                </span>
              </div>
            </div>
          )}
        </div>
      </section>
    </div>
  );
}
