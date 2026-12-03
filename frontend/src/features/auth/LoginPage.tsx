import { useState, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { useQueryClient } from '@tanstack/react-query';
import { Coffee, Loader2, Lock, User } from 'lucide-react';
import { apiRequest, ApiError } from '@/shared/api/client';
import type { LoginResponse } from '@/shared/types/api';

export function LoginPage() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setErrorMsg('');

    try {
      const resp = await apiRequest<LoginResponse>('/api/v1/auth/login', {
        method: 'POST',
        body: JSON.stringify({ username: username.trim(), password }),
      });

      // Clear any previous user's cached queries and seed fresh principal
      queryClient.clear();
      queryClient.setQueryData(['auth-me'], resp.user);

      if (resp.user.role_code === 'DEVELOPER') {
        navigate('/dev/console', { replace: true });
      } else if (resp.user.role_code === 'KITCHEN') {
        navigate('/kitchen', { replace: true });
      } else if (resp.user.role_code === 'OWNER') {
        navigate('/admin/dashboard', { replace: true });
      } else {
        navigate('/cashier', { replace: true });
      }
    } catch (err) {
      setErrorMsg(err instanceof ApiError ? err.message : 'Gagal terhubung ke server.');
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-[#FAF7F2] px-5 py-10">
      <div className="w-full max-w-sm rounded-2xl border border-[#E4D8C8] bg-[#FFFDF9] p-6 sm:p-7">
        <div className="flex items-center gap-3">
          <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-[#2C1E16] text-[#F1E8DC]">
            <Coffee className="h-5 w-5" />
          </div>
          <div>
            <h1 className="text-lg font-extrabold tracking-tight text-[#2C1E16]">WarkopOrder</h1>
            <p className="text-xs text-[#756458]">Masuk Panel Staf & Owner</p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="mt-6 space-y-4">
          <div>
            <label htmlFor="username" className="mb-1.5 block text-xs font-bold text-[#2C1E16]">
              Username
            </label>
            <div className="relative">
              <User className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[#8C7A6B]" />
              <input
                id="username"
                type="text"
                autoComplete="username"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="kasir / dapur / owner"
                className="h-11 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] pl-10 pr-3.5 text-sm text-[#2C1E16] focus:border-[#5C3D2E] focus:bg-[#FFFDF9] focus:outline-none"
              />
            </div>
          </div>

          <div>
            <label htmlFor="password" className="mb-1.5 block text-xs font-bold text-[#2C1E16]">
              Password
            </label>
            <div className="relative">
              <Lock className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-[#8C7A6B]" />
              <input
                id="password"
                type="password"
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="Masukkan password"
                className="h-11 w-full rounded-xl border border-[#D8C9B6] bg-[#FAF7F2] pl-10 pr-3.5 text-sm text-[#2C1E16] focus:border-[#5C3D2E] focus:bg-[#FFFDF9] focus:outline-none"
              />
            </div>
          </div>

          {errorMsg && (
            <p role="alert" className="rounded-xl border border-[#FCA5A5] bg-[#FEE2E2] px-3.5 py-2.5 text-xs font-medium text-[#991B1B]">
              {errorMsg}
            </p>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="flex h-11 w-full cursor-pointer items-center justify-center gap-2 rounded-xl bg-[#2C1E16] text-sm font-bold text-white transition-colors hover:bg-[#3F2C21] disabled:opacity-60"
          >
            {submitting && <Loader2 className="h-4 w-4 animate-spin" />}
            {submitting ? 'Memeriksa...' : 'Masuk'}
          </button>
        </form>

        <div className="mt-5 rounded-xl border border-[#E4D8C8] bg-[#FAF7F2] p-3.5">
          <p className="text-[11px] font-bold text-[#5C3D2E]">
            Akun Demo (Sementara) — klik untuk isi otomatis:
          </p>
          <div className="mt-2 grid grid-cols-3 gap-1.5">
            {[
              { label: 'Owner', user: 'owner', pass: 'owner123' },
              { label: 'Kasir', user: 'kasir', pass: 'kasir123' },
              { label: 'Dapur', user: 'dapur', pass: 'dapur123' },
            ].map((acc) => (
              <button
                key={acc.user}
                type="button"
                onClick={() => {
                  setUsername(acc.user);
                  setPassword(acc.pass);
                  setErrorMsg('');
                }}
                className="cursor-pointer rounded-lg border border-[#D8C9B6] bg-[#FFFDF9] px-2 py-1.5 text-left transition-colors hover:border-[#B8502C]"
              >
                <span className="block text-[11px] font-bold text-[#2C1E16]">{acc.label}</span>
                <span className="font-num block text-[10px] text-[#756458]">{acc.user}</span>
              </button>
            ))}
          </div>
        </div>

        <div className="mt-5 border-t border-[#EFE7DC] pt-4 text-center">
          <Link to="/" className="text-xs font-semibold text-[#756458] hover:text-[#2C1E16]">
            Kembali ke Beranda
          </Link>
        </div>
      </div>
    </div>
  );
}
