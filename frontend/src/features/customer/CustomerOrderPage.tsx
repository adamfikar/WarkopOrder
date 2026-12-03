import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { useQuery } from '@tanstack/react-query';
import { AlertCircle, ChevronRight, Clock, Coffee, Plus, Receipt, Search, ShoppingBag, X } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { MenuCatalogResponse, MenuItem, OrderView, QRContextResponse } from '@/shared/types/api';
import { formatRupiah, formatTimeWIB } from '@/shared/utils/format';
import { calcCartSubtotal, useCartStore } from './cartStore';
import { ModifierSheet } from './ModifierSheet';
import { CartCheckoutSheet } from './CartCheckoutSheet';
import { getSavedCustomerOrders, saveCustomerOrder, type SavedOrderSummary } from './orderHistoryStore';

export function CustomerOrderPage() {
  const { token = '' } = useParams<{ token: string }>();
  const navigate = useNavigate();

  const { items, setQRToken, addItem } = useCartStore();
  const [activeCategoryId, setActiveCategoryId] = useState<string>('ALL');
  const [search, setSearch] = useState('');
  const [selectedMenu, setSelectedMenu] = useState<MenuItem | null>(null);
  const [cartOpen, setCartOpen] = useState(false);
  const [historyOpen, setHistoryOpen] = useState(false);
  const [historyScope, setHistoryScope] = useState<'THIS_TABLE' | 'ALL'>('THIS_TABLE');
  const [savedOrders, setSavedOrders] = useState<SavedOrderSummary[]>(() =>
    getSavedCustomerOrders(),
  );
  const historyDialogRef = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = historyDialogRef.current;
    if (!dialog) return;
    if (historyOpen) {
      setSavedOrders(getSavedCustomerOrders());
      if (!dialog.open) dialog.showModal();
    } else if (dialog.open) {
      dialog.close();
    }
  }, [historyOpen]);

  useEffect(() => {
    setQRToken(token);
    if (token) {
      sessionStorage.setItem('warkop_last_qr_token', token);
    }
  }, [token, setQRToken]);

  const qrQuery = useQuery({
    queryKey: ['public-qr', token],
    queryFn: () => apiRequest<QRContextResponse>(`/api/v1/public/qr/${encodeURIComponent(token)}`),
    enabled: Boolean(token),
    retry: false,
  });

  const menuQuery = useQuery({
    queryKey: ['public-menu'],
    queryFn: () => apiRequest<MenuCatalogResponse>('/api/v1/public/menu'),
    enabled: qrQuery.isSuccess,
  });

  const filteredMenus = useMemo(() => {
    const list = menuQuery.data?.menus ?? [];
    const q = search.trim().toLowerCase();
    return list.filter((m) => {
      if (activeCategoryId !== 'ALL' && m.category_id !== activeCategoryId) return false;
      if (q && !m.name.toLowerCase().includes(q) && !m.description.toLowerCase().includes(q)) {
        return false;
      }
      return true;
    });
  }, [menuQuery.data, activeCategoryId, search]);

  const totalQty = items.reduce((sum, it) => sum + it.quantity, 0);
  const subtotal = calcCartSubtotal(items);

  function handleMenuClick(menu: MenuItem) {
    if (!menu.is_available) return;
    setSelectedMenu(menu);
  }

  function handleOrderCreated(order: OrderView) {
    if (order.order_token) {
      const updated = saveCustomerOrder({
        order_token: order.order_token,
        order_number: order.order_number,
        table_code: order.table_code || 'TAKEAWAY',
        table_name: order.table_name || 'Takeaway',
        total_amount: order.total_amount,
        created_at: order.created_at,
      });
      setSavedOrders(updated);
      navigate(`/track/${encodeURIComponent(order.order_token)}`, {
        state: { initialOrder: order },
      });
    }
  }

  if (qrQuery.isLoading) {
    return (
      <div className="mx-auto flex min-h-screen max-w-xl flex-col items-center justify-center px-6 text-center">
        <Coffee className="h-8 w-8 animate-pulse text-[#5C3D2E]" />
        <p className="mt-3 text-sm font-medium text-[#756458]">Memeriksa QR meja...</p>
      </div>
    );
  }

  if (qrQuery.isError) {
    const msg =
      qrQuery.error instanceof ApiError
        ? qrQuery.error.message
        : 'QR meja tidak valid atau tidak dapat diakses.';
    return (
      <div className="mx-auto flex min-h-screen max-w-md flex-col items-center justify-center px-6 text-center">
        <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-6">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-[#FEE2E2] text-[#B42318]">
            <AlertCircle className="h-6 w-6" />
          </div>
          <h1 className="mt-4 text-lg font-bold text-[#2C1E16]">QR Meja Tidak Berlaku</h1>
          <p className="mt-2 text-sm leading-relaxed text-[#756458]">{msg}</p>
          <p className="mt-4 text-xs font-medium text-[#5C3D2E]">
            Silakan pindai ulang QR di meja atau pesan langsung di kasir.
          </p>
        </div>
      </div>
    );
  }

  const { table, store, has_active_session, is_store_open } = qrQuery.data!;
  const thisTableOrders = savedOrders.filter((o) => o.table_code === table.code);
  const displayedHistory = historyScope === 'THIS_TABLE' ? thisTableOrders : savedOrders;

  if (is_store_open === false) {
    return (
      <div className="mx-auto flex min-h-screen max-w-md flex-col items-center justify-center px-6 text-center">
        <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-7">
          <div className="mx-auto flex h-12 w-12 items-center justify-center rounded-full bg-[#F1E8DC] text-[#5C3D2E]">
            <Coffee className="h-6 w-6" />
          </div>
          <p className="mt-4 text-[11px] font-bold uppercase tracking-widest text-[#B8502C]">
            {store.outlet_name}
          </p>
          <h1 className="mt-1 text-lg font-extrabold text-[#2C1E16]">Outlet Sedang Tutup</h1>
          <p className="mt-2 text-xs leading-relaxed text-[#756458]">
            Pemesanan melalui QR meja hanya tersedia saat outlet sedang beroperasi. Silakan kembali
            saat jam buka atau hubungi kasir.
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="mx-auto min-h-screen max-w-xl bg-[#FAF7F2] pb-28">
      {/* Outlet & Table Header */}
      <header className="border-b border-[#E4D8C8] bg-[#FFFDF9] px-5 pb-4 pt-5">
        <div className="flex items-start justify-between gap-3">
          <div>
            <p className="text-[11px] font-bold uppercase tracking-[0.14em] text-[#B8502C]">
              Pesan dari Meja
            </p>
            <h1 className="mt-0.5 text-xl font-extrabold tracking-tight text-[#2C1E16]">
              {store.outlet_name}
            </h1>
            {store.outlet_tagline && (
              <p className="mt-0.5 text-xs text-[#756458]">{store.outlet_tagline}</p>
            )}
          </div>
          <div className="shrink-0 rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3 py-2 text-right">
            <p className="font-num text-xs font-bold text-[#2C1E16]">{table.code}</p>
            <p className="text-[11px] text-[#756458]">{table.name}</p>
          </div>
        </div>

        {has_active_session && (
          <div className="mt-3 rounded-xl border border-[#D9C7B0] bg-[#F1E8DC]/70 px-3.5 py-2 text-xs text-[#5C3D2E]">
            Sesi meja sedang aktif — pesanan tambahan akan otomatis masuk ke sesi yang sama.
          </div>
        )}

        {savedOrders.length > 0 && (
          <button
            type="button"
            onClick={() => {
              setHistoryScope(thisTableOrders.length > 0 ? 'THIS_TABLE' : 'ALL');
              setHistoryOpen(true);
            }}
            className="mt-3 flex w-full cursor-pointer items-center justify-between rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] px-3.5 py-2.5 text-left transition-colors hover:bg-[#F1E8DC]"
          >
            <span className="flex items-center gap-2 text-xs font-bold text-[#2C1E16]">
              <Receipt className="h-4 w-4 text-[#B8502C]" />
              <span>
                {thisTableOrders.length > 0
                  ? `Riwayat ${table.code} di HP Ini (${thisTableOrders.length})`
                  : `Riwayat Pesanan di HP Ini (${savedOrders.length})`}
              </span>
            </span>
            <span className="inline-flex items-center gap-1 text-[11px] font-bold text-[#B8502C]">
              Lihat
              <ChevronRight className="h-3.5 w-3.5" />
            </span>
          </button>
        )}

        {/* Search Input */}
        <div className="relative mt-4">
          <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[#8C7A6B]" />
          <input
            type="search"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Cari kopi, indomie, roti bakar..."
            className="h-11 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] pl-10 pr-4 text-sm text-[#2C1E16] placeholder:text-[#9C8B7E] focus:border-[#5C3D2E] focus:bg-[#FFFDF9] focus:outline-none"
          />
        </div>
      </header>

      {/* Sticky Category Tabs */}
      <nav
        aria-label="Kategori menu"
        className="no-scrollbar sticky top-0 z-20 flex gap-2 overflow-x-auto border-b border-[#E4D8C8] bg-[#FAF7F2]/95 px-5 py-3 backdrop-blur-xs"
      >
        <button
          type="button"
          onClick={() => setActiveCategoryId('ALL')}
          className={`shrink-0 rounded-full border px-3.5 py-1.5 text-xs font-bold transition-colors ${
            activeCategoryId === 'ALL'
              ? 'border-[#2C1E16] bg-[#2C1E16] text-white'
              : 'border-[#D8C9B6] bg-[#FFFDF9] text-[#5C3D2E] hover:bg-[#F1E8DC]'
          }`}
        >
          Semua Menu
        </button>
        {(menuQuery.data?.categories ?? []).map((cat) => (
          <button
            key={cat.id}
            type="button"
            onClick={() => setActiveCategoryId(cat.id)}
            className={`shrink-0 rounded-full border px-3.5 py-1.5 text-xs font-bold transition-colors ${
              activeCategoryId === cat.id
                ? 'border-[#2C1E16] bg-[#2C1E16] text-white'
                : 'border-[#D8C9B6] bg-[#FFFDF9] text-[#5C3D2E] hover:bg-[#F1E8DC]'
            }`}
          >
            {cat.name}
          </button>
        ))}
      </nav>

      {/* Menu List */}
      <main className="space-y-3 px-5 pt-4">
        {menuQuery.isLoading ? (
          <div className="space-y-3">
            {[1, 2, 3, 4].map((n) => (
              <div key={n} className="h-24 animate-pulse rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9]" />
            ))}
          </div>
        ) : filteredMenus.length === 0 ? (
          <div className="rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-8 text-center">
            <p className="text-sm font-semibold text-[#5C3D2E]">Menu tidak ditemukan.</p>
            <p className="mt-1 text-xs text-[#756458]">Coba kata kunci atau kategori lain.</p>
          </div>
        ) : (
          filteredMenus.map((menu) => (
            <article
              key={menu.id}
              onClick={() => handleMenuClick(menu)}
              className={`flex items-center justify-between gap-4 rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-4 transition-colors ${
                menu.is_available
                  ? 'cursor-pointer hover:border-[#C8B59E] active:bg-[#F6EFE6]'
                  : 'opacity-55'
              }`}
            >
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <h2 className="truncate text-[15px] font-bold text-[#2C1E16]">{menu.name}</h2>
                  {!menu.is_available && (
                    <span className="rounded bg-[#FEE2E2] px-1.5 py-0.5 text-[10px] font-bold text-[#991B1B]">
                      HABIS
                    </span>
                  )}
                </div>
                {menu.description && (
                  <p className="mt-1 line-clamp-2 text-xs leading-relaxed text-[#756458]">
                    {menu.description}
                  </p>
                )}
                <div className="mt-2.5 flex items-center gap-3">
                  <span className="font-num text-sm font-bold text-[#2C1E16]">
                    {formatRupiah(menu.base_price)}
                  </span>
                  <span className="inline-flex items-center gap-1 text-[11px] text-[#8C7A6B]">
                    <Clock className="h-3 w-3" />
                    ±{menu.prep_time_minutes} mnt
                  </span>
                  {menu.modifier_groups.length > 0 && (
                    <span className="text-[11px] font-medium text-[#B8502C]">Bisa kustom</span>
                  )}
                </div>
              </div>

              <button
                type="button"
                disabled={!menu.is_available}
                onClick={(e) => {
                  e.stopPropagation();
                  handleMenuClick(menu);
                }}
                aria-label={`Tambah ${menu.name}`}
                className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] text-[#2C1E16] transition-colors hover:border-[#B8502C] hover:bg-[#B8502C] hover:text-white disabled:cursor-not-allowed"
              >
                <Plus className="h-4 w-4" />
              </button>
            </article>
          ))
        )}
      </main>

      {/* Sticky Bottom Cart Bar */}
      {totalQty > 0 && (
        <div className="fixed inset-x-0 bottom-0 z-30 border-t border-[#E4D8C8] bg-[#FFFDF9]/95 px-5 py-3 backdrop-blur-xs">
          <div className="mx-auto max-w-xl">
            <button
              type="button"
              onClick={() => setCartOpen(true)}
              className="flex h-12 w-full items-center justify-between rounded-xl bg-[#2C1E16] px-4 text-sm font-bold text-white transition-colors hover:bg-[#3F2C21]"
            >
              <span className="flex items-center gap-2.5">
                <span className="font-num flex h-6 min-w-6 items-center justify-center rounded-md bg-[#B8502C] px-1.5 text-xs font-bold">
                  {totalQty}
                </span>
                <ShoppingBag className="h-4 w-4" />
                <span>Lihat Keranjang</span>
              </span>
              <span className="font-num">{formatRupiah(subtotal)}</span>
            </button>
          </div>
        </div>
      )}

      {/* Modifier Bottom Sheet */}
      <ModifierSheet
        menu={selectedMenu}
        onClose={() => setSelectedMenu(null)}
        onConfirm={(m, qty, opts, note) => addItem(m, qty, opts, note)}
      />

      {/* Checkout Drawer */}
      <CartCheckoutSheet
        open={cartOpen}
        onClose={() => setCartOpen(false)}
        table={table}
        store={store}
        onOrderCreated={handleOrderCreated}
      />

      {/* Device Order History Sheet */}
      <dialog
        ref={historyDialogRef}
        className="warkop-sheet"
        onCancel={(e) => {
          e.preventDefault();
          setHistoryOpen(false);
        }}
        onClick={(e) => {
          if (e.target === historyDialogRef.current) setHistoryOpen(false);
        }}
      >
        <div className="flex max-h-[82vh] flex-col rounded-t-2xl border border-[#E4D8C8] bg-[#FFFDF9] sm:rounded-2xl">
          <div className="flex items-center justify-between border-b border-[#E4D8C8] px-5 py-4">
            <div>
              <h2 className="text-base font-bold text-[#2C1E16]">Riwayat Pesanan Saya</h2>
              <p className="text-xs text-[#756458]">
                Tersimpan otomatis di perangkat ini untuk melacak status & struk
              </p>
            </div>
            <button
              type="button"
              onClick={() => setHistoryOpen(false)}
              aria-label="Tutup riwayat"
              className="flex h-9 w-9 cursor-pointer items-center justify-center rounded-full border border-[#E4D8C8] bg-[#FAF7F2] text-[#5C3D2E]"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
          <div className="flex-1 space-y-2.5 overflow-y-auto px-5 py-4">
            <div className="grid grid-cols-2 gap-1 rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-1 text-xs">
              <button
                type="button"
                onClick={() => setHistoryScope('THIS_TABLE')}
                className={`h-8 cursor-pointer rounded-lg font-bold ${
                  historyScope === 'THIS_TABLE' ? 'bg-[#2C1E16] text-white' : 'text-[#5C3D2E]'
                }`}
              >
                {table.code} ({thisTableOrders.length})
              </button>
              <button
                type="button"
                onClick={() => setHistoryScope('ALL')}
                className={`h-8 cursor-pointer rounded-lg font-bold ${
                  historyScope === 'ALL' ? 'bg-[#2C1E16] text-white' : 'text-[#5C3D2E]'
                }`}
              >
                Semua Meja ({savedOrders.length})
              </button>
            </div>

            {displayedHistory.length === 0 ? (
              <p className="py-6 text-center text-xs text-[#756458]">
                Belum ada riwayat pesanan di {table.code} pada HP ini.
              </p>
            ) : (
              displayedHistory.map((ord) => (
                <Link
                  key={ord.order_token}
                  to={`/track/${encodeURIComponent(ord.order_token)}`}
                  onClick={() => setHistoryOpen(false)}
                  className="flex items-center justify-between gap-3 rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-3.5 transition-colors hover:border-[#B8502C]"
                >
                  <div>
                    <p className="font-num text-sm font-extrabold text-[#2C1E16]">
                      {ord.order_number}
                    </p>
                    <p className="mt-0.5 text-xs text-[#756458]">
                      {ord.table_name} • {formatTimeWIB(ord.created_at)} WIB
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <span className="font-num text-xs font-bold text-[#5C3D2E]">
                      {formatRupiah(ord.total_amount)}
                    </span>
                    <ChevronRight className="h-4 w-4 text-[#B8502C]" />
                  </div>
                </Link>
              ))
            )}
          </div>
        </div>
      </dialog>
    </div>
  );
}
