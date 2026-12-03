import { useState } from 'react';
import { Link } from 'react-router-dom';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Banknote, FlaskConical, QrCode, RotateCcw } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { OrderView } from '@/shared/types/api';
import { formatRupiah } from '@/shared/utils/format';
import { QRCodeCard } from '@/shared/ui/QRCodeCard';

interface AttemptView {
  id: string;
  merchant_order_id: string;
  requested_amount: number;
  provider_reference: string;
  qr_string: string;
  payment_url: string;
  status: string;
  is_late_paid: boolean;
  review_note: string;
  expires_at: string;
}

interface OrderPaymentSummary {
  order_id: string;
  total_amount: number;
  paid_amount: number;
  remaining_amount: number;
  duitku_env: string;
  mock_mode: boolean;
  callback_url?: string;
  attempts: AttemptView[];
}

interface OrderPaymentPanelProps {
  order: OrderView;
  onFeedback: (msg: { type: 'ok' | 'err'; text: string }) => void;
}

export function OrderPaymentPanel({ order, onFeedback }: OrderPaymentPanelProps) {
  const queryClient = useQueryClient();
  const [payTab, setPayTab] = useState<'CASH' | 'QRIS'>(order.payment_method);
  const [allocateInput, setAllocateInput] = useState('');
  const [receivedInput, setReceivedInput] = useState('');
  const [showRefund, setShowRefund] = useState(false);
  const [refundAmount, setRefundAmount] = useState('');
  const [refundReason, setRefundReason] = useState('');
  const [refundMethod, setRefundMethod] = useState<'CASH' | 'QRIS'>('CASH');

  const payQuery = useQuery({
    queryKey: ['order-payments', order.id],
    queryFn: () => apiRequest<OrderPaymentSummary>(`/api/v1/orders/${order.id}/payments`),
    refetchInterval: 8000,
  });

  const refreshAll = () => {
    queryClient.invalidateQueries({ queryKey: ['order-payments', order.id] });
    queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
    queryClient.invalidateQueries({ queryKey: ['kitchen-queue'] });
    queryClient.invalidateQueries({ queryKey: ['payment-review-queue'] });
    queryClient.invalidateQueries({ queryKey: ['payment-refunds'] });
  };

  const remaining = payQuery.data?.remaining_amount ?? order.total_amount;
  const paidAmount = payQuery.data?.paid_amount ?? 0;
  const targetAmount = Number(allocateInput) > 0 ? Number(allocateInput) : remaining;
  const pendingAttempt = payQuery.data?.attempts.find((a) => a.status === 'PENDING');

  const confirmCashMut = useMutation({
    mutationFn: () =>
      apiRequest<{ change_amount: number; payment_number: string; payment_status: string }>(
        `/api/v1/orders/${order.id}/confirm-cash`,
        {
          method: 'POST',
          body: JSON.stringify({
            allocate_amount: targetAmount,
            received_amount: Number(receivedInput || targetAmount),
            note: '',
          }),
        },
      ),
    onSuccess: (res) => {
      onFeedback({
        type: 'ok',
        text: `Tunai ${res.payment_number} tercatat (${res.payment_status}). Kembalian: ${formatRupiah(res.change_amount)}`,
      });
      setAllocateInput('');
      setReceivedInput('');
      refreshAll();
    },
    onError: (err) =>
      onFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal konfirmasi pembayaran tunai.',
      }),
  });

  const createQrisMut = useMutation({
    mutationFn: () =>
      apiRequest<AttemptView>(`/api/v1/orders/${order.id}/qris`, {
        method: 'POST',
        body: JSON.stringify({ amount: targetAmount }),
      }),
    onSuccess: () => {
      onFeedback({ type: 'ok', text: 'QRIS dinamis berhasil dibuat.' });
      setAllocateInput('');
      refreshAll();
    },
    onError: (err) =>
      onFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal membuat QRIS.',
      }),
  });

  const reconcileMut = useMutation({
    mutationFn: (attemptId: string) =>
      apiRequest<{ status: string; message: string }>(
        `/api/v1/payments/attempts/${attemptId}/reconcile`,
        { method: 'POST' },
      ),
    onSuccess: (res) => {
      onFeedback({ type: 'ok', text: `[Reconcile ${res.status}] ${res.message}` });
      refreshAll();
    },
    onError: (err) =>
      onFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal cek status Duitku.',
      }),
  });

  const simulateMut = useMutation({
    mutationFn: ({ attemptId, scenario }: { attemptId: string; scenario: string }) =>
      apiRequest<{ status: string; message: string }>(
        `/api/v1/payments/attempts/${attemptId}/simulate`,
        {
          method: 'POST',
          body: JSON.stringify({ scenario }),
        },
      ),
    onSuccess: (res) => {
      onFeedback({ type: 'ok', text: `[Sandbox ${res.status}] ${res.message}` });
      refreshAll();
    },
    onError: (err) =>
      onFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal simulasi callback.',
      }),
  });

  const refundMut = useMutation({
    mutationFn: () =>
      apiRequest<{ refund_number: string; status: string }>(`/api/v1/orders/${order.id}/refunds`, {
        method: 'POST',
        body: JSON.stringify({
          method: refundMethod,
          amount: Number(refundAmount),
          reason: refundReason,
        }),
      }),
    onSuccess: (res) => {
      onFeedback({
        type: 'ok',
        text: `Refund ${res.refund_number} dibuat dengan status ${res.status}.`,
      });
      setShowRefund(false);
      setRefundAmount('');
      setRefundReason('');
      refreshAll();
    },
    onError: (err) =>
      onFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal mengajukan refund.',
      }),
  });

  return (
    <div className="mt-5 space-y-4">
      {/* Allocation Summary (always visible when partially paid or paid) */}
      {paidAmount > 0 && (
        <div className="rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] px-4 py-3 text-xs">
          <div className="flex justify-between text-[#1D5B3E]">
            <span>Sudah Terbayar</span>
            <span className="font-num font-bold">{formatRupiah(paidAmount)}</span>
          </div>
          <div className="mt-1 flex justify-between text-[#2C1E16]">
            <span>Sisa Tagihan</span>
            <span className="font-num font-extrabold">{formatRupiah(remaining)}</span>
          </div>
        </div>
      )}

      {/* Review Guard Banner */}
      {order.payment_status === 'REQUIRES_REVIEW' && (
        <div className="rounded-xl border border-[#FCA5A5] bg-[#FEF2F2] p-4 text-xs text-[#991B1B]">
          <p className="font-bold">Pembayaran dalam Status Review (Late Payment / Anomali)</p>
          <p className="mt-1">
            Pembuatan QRIS baru & konfirmasi bayar dikunci agar tidak terjadi pembayaran ganda.
          </p>
          <Link
            to="/cashier/payments"
            className="mt-2.5 inline-flex h-8 items-center rounded-lg bg-[#991B1B] px-3 text-[11px] font-bold text-white hover:bg-[#7F1D1D]"
          >
            Selesaikan di Halaman Review & Refund →
          </Link>
        </div>
      )}

      {/* Payment Actions when still unpaid / partially paid */}
      {remaining > 0 &&
        order.status !== 'CANCELLED' &&
        (order.payment_status === 'UNPAID' || order.payment_status === 'PARTIALLY_PAID') && (
        <div className="rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] p-4">
          <div className="flex items-center justify-between gap-2">
            <div className="grid grid-cols-2 gap-1 rounded-lg border border-[#E4D8C8] bg-[#FFFDF9] p-1">
              <button
                type="button"
                onClick={() => setPayTab('CASH')}
                className={`inline-flex h-8 items-center gap-1.5 rounded-md px-3 text-xs font-bold ${
                  payTab === 'CASH' ? 'bg-[#2E6F4E] text-white' : 'text-[#5C3D2E]'
                }`}
              >
                <Banknote className="h-3.5 w-3.5" />
                Tunai
              </button>
              <button
                type="button"
                onClick={() => setPayTab('QRIS')}
                className={`inline-flex h-8 items-center gap-1.5 rounded-md px-3 text-xs font-bold ${
                  payTab === 'QRIS' ? 'bg-[#B8502C] text-white' : 'text-[#5C3D2E]'
                }`}
              >
                <QrCode className="h-3.5 w-3.5" />
                QRIS Duitku
              </button>
            </div>
            <span className="text-[11px] font-semibold text-[#756458]">
              Dukung Split Bill (nominal sebagian)
            </span>
          </div>

          {/* Split amount input */}
          <div className="mt-3">
            <label className="mb-1 block text-[11px] font-bold text-[#5C3D2E]">
              Nominal Dibayar Sekarang (kosongkan = bayar penuh {formatRupiah(remaining)})
            </label>
            <input
              type="number"
              min={0}
              max={remaining}
              value={allocateInput}
              onChange={(e) => setAllocateInput(e.target.value)}
              placeholder={String(remaining)}
              className="font-num h-9 w-full rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] px-3 text-xs font-bold"
            />
          </div>

          {payTab === 'CASH' ? (
            <div className="mt-3 space-y-2.5">
              <div className="flex flex-wrap items-center gap-1.5">
                <input
                  type="number"
                  min={0}
                  value={receivedInput}
                  onChange={(e) => setReceivedInput(e.target.value)}
                  placeholder={`Uang diterima (min ${targetAmount})`}
                  className="font-num h-10 w-44 rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] px-3 text-xs font-bold"
                />
                <button
                  type="button"
                  onClick={() => setReceivedInput(String(targetAmount))}
                  className="h-10 rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] px-2.5 text-xs font-bold text-[#5C3D2E]"
                >
                  Pas
                </button>
                {[20000, 50000, 100000].map((v) => (
                  <button
                    key={v}
                    type="button"
                    onClick={() => setReceivedInput(String(v))}
                    className="font-num h-10 rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] px-2.5 text-xs font-bold text-[#5C3D2E]"
                  >
                    {v / 1000}rb
                  </button>
                ))}
              </div>
              {Number(receivedInput) >= targetAmount && targetAmount > 0 && (
                <p className="font-num text-xs font-bold text-[#1D5B3E]">
                  Kembalian: {formatRupiah(Number(receivedInput) - targetAmount)}
                </p>
              )}
              <button
                type="button"
                disabled={confirmCashMut.isPending}
                onClick={() => confirmCashMut.mutate()}
                className="h-10 w-full rounded-xl bg-[#2E6F4E] text-xs font-bold text-white hover:bg-[#23573C] disabled:opacity-50"
              >
                {confirmCashMut.isPending
                  ? 'Memproses...'
                  : `Konfirmasi Tunai • ${formatRupiah(targetAmount)}`}
              </button>
            </div>
          ) : (
            <div className="mt-3 space-y-3">
              {pendingAttempt ? (
                <>
                  <QRCodeCard
                    qrString={pendingAttempt.qr_string}
                    paymentUrl={pendingAttempt.payment_url}
                    amount={pendingAttempt.requested_amount}
                    expiresAt={pendingAttempt.expires_at}
                    reference={pendingAttempt.provider_reference}
                    duitkuEnv={payQuery.data?.duitku_env}
                    mockMode={payQuery.data?.mock_mode}
                    refreshing={reconcileMut.isPending}
                    onRefreshStatus={() => reconcileMut.mutate(pendingAttempt.id)}
                    onRegenerate={() => createQrisMut.mutate()}
                  />

                  {/* Sandbox Callback Simulator */}
                  {payQuery.data?.duitku_env === 'sandbox' && (
                    <div className="rounded-xl border border-[#F5D08A] bg-[#FFFBEB] p-3 text-xs">
                      <div className="flex items-center gap-1.5 font-bold text-[#92400E]">
                        <FlaskConical className="h-3.5 w-3.5" />
                        <span>Duitku Sandbox Simulator</span>
                      </div>
                      {payQuery.data.callback_url && (
                        <p className="font-num mt-1 truncate text-[10px] text-[#78350F]">
                          Callback: {payQuery.data.callback_url}
                        </p>
                      )}
                      <div className="mt-2.5 flex flex-wrap gap-1.5">
                        <button
                          type="button"
                          disabled={simulateMut.isPending}
                          onClick={() =>
                            simulateMut.mutate({ attemptId: pendingAttempt.id, scenario: 'SUCCESS' })
                          }
                          className="rounded-lg bg-[#2E6F4E] px-2.5 py-1.5 text-[11px] font-bold text-white"
                        >
                          Simulasi Bayar Sukses
                        </button>
                        <button
                          type="button"
                          disabled={simulateMut.isPending}
                          onClick={() =>
                            simulateMut.mutate({
                              attemptId: pendingAttempt.id,
                              scenario: 'AMOUNT_MISMATCH',
                            })
                          }
                          className="rounded-lg border border-[#F59E0B] bg-white px-2.5 py-1.5 text-[11px] font-bold text-[#92400E]"
                        >
                          Test Nominal Beda
                        </button>
                        <button
                          type="button"
                          disabled={simulateMut.isPending}
                          onClick={() =>
                            simulateMut.mutate({
                              attemptId: pendingAttempt.id,
                              scenario: 'LATE_PAID',
                            })
                          }
                          className="rounded-lg border border-[#DC2626] bg-white px-2.5 py-1.5 text-[11px] font-bold text-[#991B1B]"
                        >
                          Test Late Payment
                        </button>
                      </div>
                    </div>
                  )}
                </>
              ) : (
                <button
                  type="button"
                  disabled={createQrisMut.isPending}
                  onClick={() => createQrisMut.mutate()}
                  className="h-10 w-full rounded-xl bg-[#B8502C] text-xs font-bold text-white hover:bg-[#9A3F20] disabled:opacity-50"
                >
                  {createQrisMut.isPending
                    ? 'Menghubungi Duitku Sandbox...'
                    : `Buat QRIS Duitku • ${formatRupiah(targetAmount)}`}
                </button>
              )}
            </div>
          )}
        </div>
      )}

      {/* Refund Request Section (when order already has paid amount) */}
      {paidAmount > 0 && (
        <div className="border-t border-[#EFE7DC] pt-3">
          {!showRefund ? (
            <button
              type="button"
              onClick={() => {
                setRefundAmount(String(paidAmount));
                setShowRefund(true);
              }}
              className="inline-flex items-center gap-1.5 text-xs font-bold text-[#5C3D2E] hover:text-[#2C1E16]"
            >
              <RotateCcw className="h-3.5 w-3.5" />
              Ajukan Refund
            </button>
          ) : (
            <div className="space-y-2 rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] p-3.5 text-xs">
              <p className="font-bold text-[#2C1E16]">Ajukan Pengembalian Dana (Refund)</p>
              <div className="grid grid-cols-2 gap-2">
                <select
                  value={refundMethod}
                  onChange={(e) => setRefundMethod(e.target.value as 'CASH' | 'QRIS')}
                  className="h-9 rounded-lg border border-[#D8C9B6] bg-white px-2.5 font-semibold"
                >
                  <option value="CASH">Tunai (Cash)</option>
                  <option value="QRIS">QRIS / Transfer</option>
                </select>
                <input
                  type="number"
                  min={1}
                  max={paidAmount}
                  value={refundAmount}
                  onChange={(e) => setRefundAmount(e.target.value)}
                  placeholder="Nominal refund"
                  className="font-num h-9 rounded-lg border border-[#D8C9B6] bg-white px-2.5 font-bold"
                />
              </div>
              <input
                type="text"
                value={refundReason}
                onChange={(e) => setRefundReason(e.target.value)}
                placeholder="Alasan refund (wajib)..."
                className="h-9 w-full rounded-lg border border-[#D8C9B6] bg-white px-3"
              />
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={refundReason.trim().length < 3 || Number(refundAmount) <= 0 || refundMut.isPending}
                  onClick={() => refundMut.mutate()}
                  className="h-9 rounded-lg bg-[#2C1E16] px-3.5 font-bold text-white disabled:opacity-50"
                >
                  Kirim Refund
                </button>
                <button
                  type="button"
                  onClick={() => setShowRefund(false)}
                  className="h-9 rounded-lg border border-[#D8C9B6] bg-white px-3 font-semibold text-[#5C3D2E]"
                >
                  Batal
                </button>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
