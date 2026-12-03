import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ConnectionBanner } from '@/shared/ui/ConnectionBanner';
import { GlobalLoadingBar } from '@/shared/ui/GlobalLoadingBar';
import { LandingPage } from '@/features/home/LandingPage';
import { CustomerOrderPage } from '@/features/customer/CustomerOrderPage';
import { OrderTrackPage } from '@/features/customer/OrderTrackPage';
import { LoginPage } from '@/features/auth/LoginPage';
import { CashierOrdersPage } from '@/features/cashier/CashierOrdersPage';
import { TablesManagementPage } from '@/features/cashier/TablesManagementPage';
import { PaymentReviewPage } from '@/features/cashier/PaymentReviewPage';
import { CashierShiftPage } from '@/features/cashier/CashierShiftPage';
import { KitchenKDSPage } from '@/features/kitchen/KitchenKDSPage';
import { InventoryPage } from '@/features/inventory/InventoryPage';
import { OwnerDashboardPage } from '@/features/owner/OwnerDashboardPage';
import { DeveloperConsolePage } from '@/features/developer/DeveloperConsolePage';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 10_000,
      refetchOnWindowFocus: true,
      networkMode: 'always',
    },
    mutations: {
      networkMode: 'always',
    },
  },
});

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <GlobalLoadingBar />
        <ConnectionBanner />
        <Routes>
          <Route path="/" element={<LandingPage />} />
          <Route path="/order/:token" element={<CustomerOrderPage />} />
          <Route path="/track/:orderToken" element={<OrderTrackPage />} />
          <Route path="/login" element={<LoginPage />} />
          <Route path="/cashier" element={<CashierOrdersPage />} />
          <Route path="/cashier/tables" element={<TablesManagementPage />} />
          <Route path="/cashier/shifts" element={<CashierShiftPage />} />
          <Route path="/cashier/payments" element={<PaymentReviewPage />} />
          <Route path="/kitchen" element={<KitchenKDSPage />} />
          <Route path="/inventory" element={<InventoryPage />} />
          <Route path="/admin/dashboard" element={<OwnerDashboardPage />} />
          <Route path="/dev/console" element={<DeveloperConsolePage />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </BrowserRouter>
    </QueryClientProvider>
  );
}
