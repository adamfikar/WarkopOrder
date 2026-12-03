import { useState, type ReactNode } from 'react';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { BarChart3, ChefHat, Coffee, Grid2X2, LogOut, Package, Receipt, ShieldAlert, Terminal, Volume2, VolumeX, Wallet, Wifi, WifiOff } from 'lucide-react';
import { apiRequest } from '@/shared/api/client';
import type { StaffPrincipal } from '@/shared/types/api';
import { playOrderChime, useRealtimeSync } from '@/shared/hooks/useRealtimeSync';

interface StaffShellProps {
  dark?: boolean;
  allowedRoles?: Array<'DEVELOPER' | 'OWNER' | 'CASHIER' | 'KITCHEN'>;
  children: (user: StaffPrincipal) => ReactNode;
}

export function StaffShell({ dark = false, allowedRoles, children }: StaffShellProps) {
  const location = useLocation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [soundOn, setSoundOn] = useState(true);

  const meQuery = useQuery({
    queryKey: ['auth-me'],
    queryFn: () => apiRequest<StaffPrincipal>('/api/v1/auth/me'),
    staleTime: 0,
    retry: false,
  });

  const rtStatus = useRealtimeSync({
    enabled: meQuery.isSuccess,
    soundEnabled: soundOn,
  });

  async function handleLogout() {
    await apiRequest('/api/v1/auth/logout', { method: 'POST' }).catch(() => {});
    queryClient.clear();
    navigate('/login', { replace: true });
  }

  if (meQuery.isLoading) {
    return (
      <div
        className={`flex min-h-screen items-center justify-center ${
          dark ? 'bg-[#161412] text-[#B8ABA0]' : 'bg-[#FAF7F2] text-[#756458]'
        }`}
      >
        <p className="text-sm font-medium">Memuat sesi staf...</p>
      </div>
    );
  }

  if (meQuery.isError || !meQuery.data) {
    navigate('/login', { replace: true });
    return null;
  }

  const user = meQuery.data;
  const isDev = user.role_code === 'DEVELOPER';
  const homePath = isDev
    ? '/dev/console'
    : user.role_code === 'KITCHEN'
      ? '/kitchen'
      : user.role_code === 'OWNER'
        ? '/admin/dashboard'
        : '/cashier';
  const navItems = [
    { to: '/dev/console', label: 'Dev Console', icon: Terminal, show: isDev },
    { to: '/admin/dashboard', label: 'Owner', icon: BarChart3, show: isDev || user.role_code === 'OWNER' },
    { to: '/cashier', label: 'Kasir POS', icon: Receipt, show: isDev || user.role_code === 'CASHIER' || user.role_code === 'OWNER' },
    { to: '/cashier/tables', label: 'Meja', icon: Grid2X2, show: isDev || user.role_code === 'CASHIER' || user.role_code === 'OWNER' },
    { to: '/cashier/shifts', label: 'Shift & Kas', icon: Wallet, show: isDev || user.role_code === 'CASHIER' || user.role_code === 'OWNER' },
    { to: '/cashier/payments', label: 'Review', icon: ShieldAlert, show: isDev || user.role_code === 'CASHIER' || user.role_code === 'OWNER' },
    { to: '/kitchen', label: 'KDS Dapur', icon: ChefHat, show: isDev || user.role_code === 'KITCHEN' || user.role_code === 'OWNER' },
    { to: '/inventory', label: 'Inventory', icon: Package, show: isDev || user.role_code === 'KITCHEN' || user.role_code === 'OWNER' },
  ].filter((n) => n.show);

  if (allowedRoles && !isDev && !allowedRoles.includes(user.role_code)) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center bg-[#FAF7F2] px-5 text-center">
        <div className="max-w-sm rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-6">
          <p className="font-num text-xs font-bold uppercase tracking-wider text-[#B42318]">
            403 • Akses Ditolak
          </p>
          <h1 className="mt-2 text-lg font-extrabold text-[#2C1E16]">
            Halaman Tidak Sesuai Role
          </h1>
          <p className="mt-2 text-xs leading-relaxed text-[#756458]">
            Akun Anda ({user.role_name}) tidak memiliki izin untuk membuka halaman ini.
          </p>
          <Link
            to={homePath}
            className="mt-5 inline-flex h-10 items-center justify-center rounded-xl bg-[#2C1E16] px-4 text-xs font-bold text-white hover:bg-[#3F2C21]"
          >
            Kembali ke Area Kerja Saya
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className={dark ? 'min-h-screen bg-[#161412] text-[#FAF5EE]' : 'min-h-screen bg-[#FAF7F2] text-[#2C1E16]'}>
      <header
        className={`sticky top-0 z-30 border-b px-4 py-2.5 sm:px-6 ${
          dark ? 'border-[#2E2823] bg-[#1E1B18]' : 'border-[#E4D8C8] bg-[#FFFDF9]'
        }`}
      >
        <div className="mx-auto flex max-w-7xl items-center justify-between gap-3">
          {/* Brand + Horizontally Scrollable Single-Row Nav */}
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <Link to={homePath} className="flex shrink-0 items-center gap-2">
              <div
                className={`flex h-8 w-8 items-center justify-center rounded-lg ${
                  dark ? 'bg-[#C85A32] text-white' : 'bg-[#2C1E16] text-[#F1E8DC]'
                }`}
              >
                <Coffee className="h-4 w-4" />
              </div>
              <span className="hidden text-sm font-extrabold tracking-tight lg:inline">
                WarkopOrder
              </span>
            </Link>

            <nav className="no-scrollbar flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto">
              {navItems.map((item) => {
                const active = location.pathname === item.to;
                const Icon = item.icon;
                return (
                  <Link
                    key={item.to}
                    to={item.to}
                    className={`inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-lg px-2.5 py-1.5 text-xs font-bold transition-colors ${
                      active
                        ? dark
                          ? 'bg-[#C85A32] text-white'
                          : 'bg-[#2C1E16] text-white'
                        : dark
                          ? 'text-[#B8ABA0] hover:bg-[#2A2521] hover:text-white'
                          : 'text-[#5C3D2E] hover:bg-[#F1E8DC]'
                    }`}
                  >
                    <Icon className="h-3.5 w-3.5 shrink-0" />
                    {item.label}
                  </Link>
                );
              })}
            </nav>
          </div>

          {/* Right Status & Controls (always pinned single-row on the right) */}
          <div className="flex shrink-0 items-center gap-2">
            {/* Realtime Connection Pill */}
            <div
              title={
                rtStatus === 'LIVE'
                  ? 'Terhubung realtime (SSE)'
                  : 'Mode polling fallback aktif'
              }
              className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-bold ${
                rtStatus === 'LIVE'
                  ? dark
                    ? 'border-[#2E6F4E] bg-[#163325] text-[#86EFAC]'
                    : 'border-[#A7D7BC] bg-[#E6F4EC] text-[#1D5B3E]'
                  : dark
                    ? 'border-[#854D0E] bg-[#3B2608] text-[#FDE68A]'
                    : 'border-[#F5D08A] bg-[#FEF3C7] text-[#92400E]'
              }`}
            >
              {rtStatus === 'LIVE' ? (
                <Wifi className="h-3 w-3" />
              ) : (
                <WifiOff className="h-3 w-3" />
              )}
              <span>{rtStatus === 'LIVE' ? 'LIVE' : 'POLLING'}</span>
            </div>

            <button
              type="button"
              onClick={() => {
                setSoundOn((prev) => {
                  const next = !prev;
                  if (next) playOrderChime();
                  return next;
                });
              }}
              title={soundOn ? 'Matikan suara notifikasi' : 'Aktifkan & tes suara notifikasi'}
              className={`flex h-8 w-8 items-center justify-center rounded-lg border ${
                dark
                  ? 'border-[#332D28] bg-[#26221E] text-[#D6C7B8] hover:bg-[#332D28]'
                  : 'border-[#D8C9B6] bg-[#FAF7F2] text-[#5C3D2E] hover:bg-[#F1E8DC]'
              }`}
            >
              {soundOn ? <Volume2 className="h-3.5 w-3.5" /> : <VolumeX className="h-3.5 w-3.5" />}
            </button>

            <span
              title={user.full_name}
              className={`hidden max-w-[130px] truncate text-xs font-semibold xl:inline ${
                dark ? 'text-[#B8ABA0]' : 'text-[#5C3D2E]'
              }`}
            >
              {user.full_name}
            </span>

            <button
              type="button"
              onClick={handleLogout}
              className={`inline-flex h-8 items-center gap-1 rounded-lg border px-2.5 text-xs font-bold ${
                dark
                  ? 'border-[#4A2525] bg-[#2D1818] text-[#FCA5A5] hover:bg-[#3F2020]'
                  : 'border-[#E4D8C8] bg-[#FFFDF9] text-[#991B1B] hover:bg-[#FEE2E2]'
              }`}
            >
              <LogOut className="h-3.5 w-3.5" />
              <span className="hidden sm:inline">Keluar</span>
            </button>
          </div>
        </div>
      </header>

      {children(user)}
    </div>
  );
}
