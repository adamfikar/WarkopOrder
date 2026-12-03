const idrFormatter = new Intl.NumberFormat('id-ID', {
  style: 'currency',
  currency: 'IDR',
  maximumFractionDigits: 0,
});

export function formatRupiah(amount: number): string {
  return idrFormatter.format(Math.round(amount));
}

export function formatTimeWIB(iso: string, timeZone = 'Asia/Jakarta'): string {
  const d = new Date(iso);
  return new Intl.DateTimeFormat('id-ID', {
    hour: '2-digit',
    minute: '2-digit',
    timeZone,
  }).format(d);
}

export function formatDateTimeWIB(iso: string, timeZone = 'Asia/Jakarta'): string {
  const d = new Date(iso);
  return new Intl.DateTimeFormat('id-ID', {
    day: '2-digit',
    month: 'short',
    year: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
    timeZone,
  }).format(d);
}

export function getTodayWIBDateString(offsetDays = 0): string {
  const d = new Date(Date.now() + offsetDays * 86_400_000);
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Asia/Jakarta',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(d);
  const y = parts.find((p) => p.type === 'year')?.value ?? '2026';
  const m = parts.find((p) => p.type === 'month')?.value ?? '01';
  const day = parts.find((p) => p.type === 'day')?.value ?? '01';
  return `${y}-${m}-${day}`;
}

export function generateIdempotencyKey(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  return `idem-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

export const ORDER_STATUS_META: Record<
  string,
  { label: string; description: string; badgeClass: string }
> = {
  WAITING_PAYMENT: {
    label: 'Menunggu Pembayaran',
    description: 'Selesaikan pembayaran agar pesanan segera diproses dapur.',
    badgeClass: 'bg-[#FEF3C7] text-[#92400E] border-[#F5D08A]',
  },
  NEW: {
    label: 'Masuk Antrean',
    description: 'Pesanan sudah diterima kasir & dapur, menunggu dimasak.',
    badgeClass: 'bg-[#F1E8DC] text-[#5C3D2E] border-[#D9C7B0]',
  },
  COOKING: {
    label: 'Sedang Dibuat',
    description: 'Barista & dapur sedang menyiapkan pesanan Anda.',
    badgeClass: 'bg-[#FFEDD5] text-[#9A3412] border-[#FDBA74]',
  },
  READY: {
    label: 'Siap Disajikan',
    description: 'Pesanan sudah selesai dan segera diantar ke meja.',
    badgeClass: 'bg-[#DCFCE7] text-[#166534] border-[#86EFAC]',
  },
  SERVED: {
    label: 'Sudah Disajikan',
    description: 'Selamat menikmati hidangan Anda!',
    badgeClass: 'bg-[#E6F4EC] text-[#1D5B3E] border-[#A7D7BC]',
  },
  CANCELLED: {
    label: 'Dibatalkan',
    description: 'Pesanan ini telah dibatalkan.',
    badgeClass: 'bg-[#FEE2E2] text-[#991B1B] border-[#FCA5A5]',
  },
};

export const PAYMENT_STATUS_META: Record<string, { label: string; badgeClass: string }> = {
  UNPAID: { label: 'Belum Dibayar', badgeClass: 'bg-[#FEF3C7] text-[#92400E] border-[#F5D08A]' },
  PARTIALLY_PAID: { label: 'Dibayar Sebagian', badgeClass: 'bg-[#FFEDD5] text-[#9A3412] border-[#FDBA74]' },
  PAID: { label: 'Lunas', badgeClass: 'bg-[#DCFCE7] text-[#166534] border-[#86EFAC]' },
  EXPIRED: { label: 'Kedaluwarsa', badgeClass: 'bg-[#F3F4F6] text-[#4B5563] border-[#D1D5DB]' },
  PARTIALLY_REFUNDED: { label: 'Refund Sebagian', badgeClass: 'bg-[#EDE9FE] text-[#5B21B6] border-[#C4B5FD]' },
  REFUNDED: { label: 'Dana Dikembalikan', badgeClass: 'bg-[#EDE9FE] text-[#5B21B6] border-[#C4B5FD]' },
  REQUIRES_REVIEW: { label: 'Perlu Dicek Kasir', badgeClass: 'bg-[#FEE2E2] text-[#991B1B] border-[#FCA5A5]' },
};

export const ITEM_STATUS_LABEL: Record<string, string> = {
  NEW: 'Antrean',
  COOKING: 'Dimasak',
  READY: 'Siap',
  SERVED: 'Disajikan',
  CANCELLED: 'Batal',
};

export const TABLE_STATUS_LABEL: Record<string, string> = {
  AVAILABLE: 'Kosong',
  OCCUPIED: 'Terisi',
  NEEDS_CLEANING: 'Perlu Dibersihkan',
  MAINTENANCE: 'Dalam Perbaikan',
};

export const STOCK_MOVEMENT_LABEL: Record<string, string> = {
  RESTOCK: 'Stok Masuk',
  SALE: 'Pemakaian Order',
  WASTE: 'Rusak / Terbuang',
  ADJUSTMENT: 'Penyesuaian',
  OPNAME_ADJUSTMENT: 'Hasil Opname',
  REVERSAL: 'Pembatalan Mutasi',
};

export const APPROVAL_STATUS_LABEL: Record<string, string> = {
  DRAFT: 'Draf',
  PENDING_APPROVAL: 'Menunggu Persetujuan',
  APPROVED: 'Disetujui',
  PROCESSING: 'Diproses',
  POSTED: 'Selesai & Tercatat',
  COMPLETED: 'Selesai',
  REJECTED: 'Ditolak',
  FAILED: 'Gagal',
};
