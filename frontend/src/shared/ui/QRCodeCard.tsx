import { useEffect, useState } from 'react';
import QRCode from 'qrcode';
import { Clock, ExternalLink, Loader2, RefreshCw } from 'lucide-react';
import { formatRupiah } from '@/shared/utils/format';

interface QRCodeCardProps {
  qrString: string;
  paymentUrl?: string;
  amount: number;
  expiresAt: string;
  reference?: string;
  duitkuEnv?: string;
  mockMode?: boolean;
  onRefreshStatus?: () => void;
  onRegenerate?: () => void;
  refreshing?: boolean;
  regenerating?: boolean;
}

function getRemainingSeconds(iso: string): number {
  return Math.max(0, Math.floor((new Date(iso).getTime() - Date.now()) / 1000));
}

export function QRCodeCard({
  qrString,
  paymentUrl,
  amount,
  expiresAt,
  reference,
  duitkuEnv,
  mockMode,
  onRefreshStatus,
  onRegenerate,
  refreshing,
  regenerating,
}: QRCodeCardProps) {
  const [dataUrl, setDataUrl] = useState<string>('');
  const [remSec, setRemSec] = useState<number>(() => getRemainingSeconds(expiresAt));

  useEffect(() => {
    setRemSec(getRemainingSeconds(expiresAt));
    const timer = window.setInterval(() => {
      setRemSec(getRemainingSeconds(expiresAt));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [expiresAt]);

  useEffect(() => {
    if (!qrString) {
      setDataUrl('');
      return;
    }
    let cancelled = false;
    QRCode.toDataURL(qrString, {
      width: 220,
      margin: 2,
      color: { dark: '#2C1E16', light: '#FFFDF9' },
    })
      .then((url) => {
        if (!cancelled) setDataUrl(url);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [qrString]);

  const mins = Math.floor(remSec / 60);
  const secs = remSec % 60;
  const expired = remSec <= 0;

  return (
    <div className="rounded-2xl border border-[#D8C9B6] bg-[#FAF7F2] p-4 text-center">
      <div className="flex items-center justify-between gap-2 text-xs">
        <span className="font-bold uppercase tracking-wider text-[#2C1E16]">QRIS Dinamis</span>
        {duitkuEnv === 'sandbox' && (
          <span className="rounded bg-[#FEF3C7] px-2 py-0.5 text-[10px] font-bold text-[#92400E]">
            {mockMode ? 'SANDBOX MOCK' : 'DUITKU SANDBOX'}
          </span>
        )}
      </div>

      <p className="font-num mt-2 text-xl font-extrabold text-[#2C1E16]">{formatRupiah(amount)}</p>

      {dataUrl ? (
        <div className="mx-auto mt-3 inline-block rounded-xl border border-[#E4D8C8] bg-[#FFFDF9] p-2.5">
          <img
            src={dataUrl}
            alt="Kode QRIS Pembayaran"
            className={`h-48 w-48 ${expired ? 'opacity-30 grayscale' : ''}`}
          />
        </div>
      ) : paymentUrl ? (
        <a
          href={paymentUrl}
          target="_blank"
          rel="noreferrer"
          className="mt-3 inline-flex items-center gap-1.5 rounded-xl bg-[#B8502C] px-4 py-2.5 text-xs font-bold text-white"
        >
          Buka Halaman Pembayaran Duitku
          <ExternalLink className="h-3.5 w-3.5" />
        </a>
      ) : null}

      <div className="mt-3 flex items-center justify-center gap-1.5 text-xs font-bold">
        <Clock className={`h-3.5 w-3.5 ${expired ? 'text-[#B42318]' : 'text-[#5C3D2E]'}`} />
        {expired ? (
          <span className="text-[#B42318]">QRIS kedaluwarsa — buat QRIS baru</span>
        ) : (
          <span className="font-num text-[#5C3D2E]">
            Berlaku {String(mins).padStart(2, '0')}:{String(secs).padStart(2, '0')}
          </span>
        )}
      </div>

      {reference && (
        <p className="font-num mt-1 text-[10px] text-[#8C7A6B]">Ref: {reference}</p>
      )}

      <div className="mt-3 flex flex-wrap justify-center gap-2">
        {onRefreshStatus && (
          <button
            type="button"
            disabled={refreshing}
            onClick={onRefreshStatus}
            className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-xl border border-[#D8C9B6] bg-[#FFFDF9] px-3 text-xs font-bold text-[#2C1E16] hover:bg-[#F1E8DC] disabled:opacity-60"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${refreshing ? 'animate-spin' : ''}`} />
            {refreshing ? 'Memeriksa...' : 'Cek Status'}
          </button>
        )}
        {expired && onRegenerate && (
          <button
            type="button"
            disabled={regenerating}
            onClick={onRegenerate}
            className="inline-flex h-9 cursor-pointer items-center gap-1.5 rounded-xl bg-[#B8502C] px-3.5 text-xs font-bold text-white hover:bg-[#9A3F20] disabled:opacity-60"
          >
            {regenerating && <Loader2 className="h-3.5 w-3.5 animate-spin" />}
            {regenerating ? 'Membuat QRIS...' : 'Buat QRIS Baru'}
          </button>
        )}
      </div>
    </div>
  );
}
