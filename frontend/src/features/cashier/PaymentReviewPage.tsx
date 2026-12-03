import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { AlertTriangle, CheckCircle2, RotateCcw, ShieldAlert } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { StaffPrincipal } from '@/shared/types/api';
import { APPROVAL_STATUS_LABEL, formatRupiah, formatTimeWIB } from '@/shared/utils/format';
import { StaffShell } from '@/shared/ui/StaffShell';

interface ReviewAttempt {
  id: string;
  order_id: string;
  order_number: string;
  merchant_order_id: string;
  requested_amount: number;
  provider_reference: string;
  status: string;
  is_late_paid: boolean;
  review_note: string;
  created_at: string;
}

interface RefundItem {
  id: string;
  order_id: string;
  order_number: string;
  refund_number: string;
  method: string;
  amount: number;
  reason: string;
  status: string;
  created_at: string;
}

export function PaymentReviewPage() {
  return <StaffShell allowedRoles={['CASHIER', 'OWNER']}>{(user) => <PaymentReviewContent user={user} />}</StaffShell>;
}

function PaymentReviewContent({ user }: { user: StaffPrincipal }) {
  const queryClient = useQueryClient();
  const [notes, setNotes] = useState<Record<string, string>>({});
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const reviewQuery = useQuery({
    queryKey: ['payment-review-queue'],
    queryFn: () => apiRequest<ReviewAttempt[]>('/api/v1/payments/review'),
    refetchInterval: 10000,
  });

  const refundsQuery = useQuery({
    queryKey: ['payment-refunds'],
    queryFn: () => apiRequest<RefundItem[]>('/api/v1/refunds'),
    refetchInterval: 10000,
  });

  const resolveMut = useMutation({
    mutationFn: ({
      attemptId,
      decision,
      note,
    }: {
      attemptId: string;
      decision: 'ACCEPT_FULFILL' | 'MARK_FOR_REFUND';
      note: string;
    }) =>
      apiRequest(`/api/v1/payments/review/${attemptId}/resolve`, {
        method: 'POST',
        body: JSON.stringify({ decision, note }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Keputusan review berhasil disimpan dan masuk audit log.' });
      queryClient.invalidateQueries({ queryKey: ['payment-review-queue'] });
      queryClient.invalidateQueries({ queryKey: ['payment-refunds'] });
      queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
    },
    onError: (err) =>
      setFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal memproses keputusan review.',
      }),
  });

  const approveRefundMut = useMutation({
    mutationFn: ({ refundId, approve }: { refundId: string; approve: boolean }) =>
      apiRequest(`/api/v1/refunds/${refundId}/approve`, {
        method: 'POST',
        body: JSON.stringify({ approve }),
      }),
    onSuccess: () => {
      setFeedback({ type: 'ok', text: 'Status refund berhasil diperbarui.' });
      queryClient.invalidateQueries({ queryKey: ['payment-refunds'] });
      queryClient.invalidateQueries({ queryKey: ['staff-orders'] });
    },
    onError: (err) =>
      setFeedback({
        type: 'err',
        text: err instanceof ApiError ? err.message : 'Gagal memproses persetujuan refund.',
      }),
  });

  return (
    <main className="mx-auto max-w-6xl space-y-6 px-4 py-5 sm:px-6">
      <div>
        <h1 className="text-lg font-extrabold tracking-tight text-[#2C1E16]">
          Rekonsiliasi, Late Payment & Refund
        </h1>
        <p className="text-xs text-[#756458]">
          Tangani pembayaran terlambat, selisih nominal callback, dan persetujuan refund.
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

      {/* Review Queue */}
      <section className="space-y-3">
        <div className="flex items-center gap-2">
          <ShieldAlert className="h-4 w-4 text-[#B8502C]" />
          <h2 className="text-xs font-bold uppercase tracking-wider text-[#756458]">
            Antrean Perlu Review ({reviewQuery.data?.length ?? 0})
          </h2>
        </div>

        {(reviewQuery.data ?? []).length === 0 ? (
          <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-8 text-center">
            <CheckCircle2 className="mx-auto h-7 w-7 text-[#2E6F4E]" />
            <p className="mt-2 text-sm font-semibold text-[#2C1E16]">Tidak ada anomali pembayaran.</p>
          </div>
        ) : (
          <div className="grid gap-3 md:grid-cols-2">
            {(reviewQuery.data ?? []).map((att) => {
              const noteVal = notes[att.id] ?? '';
              return (
                <article
                  key={att.id}
                  className="rounded-2xl border border-[#F5D08A] bg-[#FFFDF9] p-4"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <span className="font-num text-sm font-extrabold text-[#2C1E16]">
                        {att.order_number}
                      </span>
                      <p className="font-num text-[11px] text-[#756458]">
                        {att.merchant_order_id} • {formatTimeWIB(att.created_at)} WIB
                      </p>
                    </div>
                    <span className="inline-flex items-center gap-1 rounded-full bg-[#FEE2E2] px-2.5 py-0.5 text-[10px] font-bold text-[#991B1B]">
                      <AlertTriangle className="h-3 w-3" />
                      {att.is_late_paid ? 'Bayar Terlambat' : 'Perlu Dicek'}
                    </span>
                  </div>

                  <p className="mt-2 text-xs text-[#5C3D2E]">{att.review_note}</p>
                  <p className="font-num mt-2 text-sm font-bold text-[#2C1E16]">
                    Nominal Attempt: {formatRupiah(att.requested_amount)}
                  </p>

                  <input
                    type="text"
                    value={noteVal}
                    onChange={(e) => setNotes((prev) => ({ ...prev, [att.id]: e.target.value }))}
                    placeholder="Catatan keputusan (wajib min. 3 karakter)..."
                    className="mt-3 h-9 w-full rounded-lg border border-[#D8C9B6] bg-[#FAF7F2] px-3 text-xs"
                  />

                  <div className="mt-3 grid grid-cols-2 gap-2">
                    <button
                      type="button"
                      disabled={noteVal.trim().length < 3 || resolveMut.isPending}
                      onClick={() =>
                        resolveMut.mutate({
                          attemptId: att.id,
                          decision: 'ACCEPT_FULFILL',
                          note: noteVal,
                        })
                      }
                      className="h-9 rounded-xl bg-[#2E6F4E] text-xs font-bold text-white disabled:opacity-45"
                    >
                      Terima & Proses
                    </button>
                    <button
                      type="button"
                      disabled={noteVal.trim().length < 3 || resolveMut.isPending}
                      onClick={() =>
                        resolveMut.mutate({
                          attemptId: att.id,
                          decision: 'MARK_FOR_REFUND',
                          note: noteVal,
                        })
                      }
                      className="h-9 rounded-xl border border-[#B42318] bg-white text-xs font-bold text-[#B42318] disabled:opacity-45"
                    >
                      Tandai Refund
                    </button>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </section>

      {/* Refund Ledger */}
      <section className="space-y-3">
        <div className="flex items-center gap-2">
          <RotateCcw className="h-4 w-4 text-[#5C3D2E]" />
          <h2 className="text-xs font-bold uppercase tracking-wider text-[#756458]">
            Daftar Refund ({refundsQuery.data?.length ?? 0})
          </h2>
        </div>

        {(refundsQuery.data ?? []).length === 0 ? (
          <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-8 text-center text-xs text-[#756458]">
            Belum ada permintaan refund.
          </div>
        ) : (
          <div className="overflow-x-auto rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9]">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[#EFE7DC] bg-[#FAF7F2] text-[11px] uppercase tracking-wider text-[#756458]">
                <tr>
                  <th className="px-4 py-3">No. Refund</th>
                  <th className="px-4 py-3">Order</th>
                  <th className="px-4 py-3">Metode</th>
                  <th className="px-4 py-3">Nominal</th>
                  <th className="px-4 py-3">Alasan</th>
                  <th className="px-4 py-3">Status</th>
                  <th className="px-4 py-3 text-right">Aksi Owner</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#EFE7DC]">
                {(refundsQuery.data ?? []).map((rf) => (
                  <tr key={rf.id}>
                    <td className="font-num px-4 py-3 font-bold text-[#2C1E16]">
                      {rf.refund_number}
                    </td>
                    <td className="font-num px-4 py-3">{rf.order_number}</td>
                    <td className="px-4 py-3 font-semibold">{rf.method}</td>
                    <td className="font-num px-4 py-3 font-bold">{formatRupiah(rf.amount)}</td>
                    <td className="px-4 py-3 text-[#5C3D2E]">{rf.reason}</td>
                    <td className="px-4 py-3">
                      <span className="rounded-full bg-[#F1E8DC] px-2.5 py-0.5 text-[10px] font-bold text-[#5C3D2E]">
                        {APPROVAL_STATUS_LABEL[rf.status] ?? rf.status}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-right">
                      {user.role_code === 'OWNER' &&
                        (rf.status === 'PENDING_APPROVAL' || rf.status === 'PROCESSING') && (
                          <div className="inline-flex gap-1.5">
                            <button
                              type="button"
                              disabled={approveRefundMut.isPending}
                              onClick={() =>
                                approveRefundMut.mutate({ refundId: rf.id, approve: true })
                              }
                              className="rounded-lg bg-[#2E6F4E] px-2.5 py-1 text-[11px] font-bold text-white"
                            >
                              Setujui
                            </button>
                            <button
                              type="button"
                              disabled={approveRefundMut.isPending}
                              onClick={() =>
                                approveRefundMut.mutate({ refundId: rf.id, approve: false })
                              }
                              className="rounded-lg border border-[#FCA5A5] bg-[#FEF2F2] px-2.5 py-1 text-[11px] font-bold text-[#B42318]"
                            >
                              Tolak
                            </button>
                          </div>
                        )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </main>
  );
}
