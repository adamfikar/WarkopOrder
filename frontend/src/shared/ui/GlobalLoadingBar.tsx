import { useEffect, useState } from 'react';
import { useIsMutating } from '@tanstack/react-query';
import { Loader2 } from 'lucide-react';
import { subscribeApiActions } from '@/shared/api/client';

export function GlobalLoadingBar() {
  const mutatingCount = useIsMutating();
  const [actionCount, setActionCount] = useState(0);

  useEffect(() => {
    return subscribeApiActions(setActionCount);
  }, []);

  const isBusy = mutatingCount > 0 || actionCount > 0;
  if (!isBusy) return null;

  return (
    <div
      role="status"
      aria-live="polite"
      className="pointer-events-none fixed inset-x-0 top-0 z-[100]"
    >
      <div className="h-1 w-full overflow-hidden bg-[#E4D8C8]">
        <div className="h-full w-1/2 animate-pulse rounded-r-full bg-[#B8502C]" />
      </div>
      <div className="mt-2 flex justify-center px-4">
        <div className="inline-flex items-center gap-2 rounded-full border border-[#D8C9B6] bg-[#2C1E16]/95 px-3.5 py-1.5 text-xs font-bold text-[#FAF7F2] shadow-md">
          <Loader2 className="h-3.5 w-3.5 animate-spin text-[#F5D08A]" />
          <span>Memproses...</span>
        </div>
      </div>
    </div>
  );
}
