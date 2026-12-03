import { WifiOff } from 'lucide-react';
import { useOnlineStatus } from '@/shared/hooks/useOnlineStatus';

export function ConnectionBanner() {
  const isOnline = useOnlineStatus();
  if (isOnline) return null;

  return (
    <div
      role="status"
      className="sticky top-0 z-50 flex items-center justify-center gap-2 border-b border-[#F5D08A] bg-[#FEF3C7] px-4 py-2 text-xs font-semibold text-[#92400E]"
    >
      <WifiOff className="h-3.5 w-3.5 shrink-0" />
      <span>Koneksi terputus. Menu mungkin dari cache — pesanan baru perlu internet aktif.</span>
    </div>
  );
}
