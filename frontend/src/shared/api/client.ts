export class ApiError extends Error {
  status: number;
  code: string;
  details?: unknown;

  constructor(status: number, code: string, message: string, details?: unknown) {
    super(message);
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

interface Envelope<T> {
  data?: T;
  error?: {
    code: string;
    message: string;
    details?: unknown;
  };
  correlation_id?: string;
}

const API_BASE = import.meta.env.VITE_API_BASE_URL ?? '';

let activeActionRequests = 0;
const actionListeners = new Set<(count: number) => void>();

function notifyActionListeners() {
  for (const listener of actionListeners) {
    listener(activeActionRequests);
  }
}

export function subscribeApiActions(listener: (count: number) => void): () => void {
  actionListeners.add(listener);
  listener(activeActionRequests);
  return () => {
    actionListeners.delete(listener);
  };
}

export async function apiRequest<T>(
  path: string,
  options: RequestInit & { idempotencyKey?: string } = {},
): Promise<T> {
  const { idempotencyKey, headers, ...rest } = options;
  const reqHeaders = new Headers(headers);
  if (!reqHeaders.has('Content-Type') && rest.body) {
    reqHeaders.set('Content-Type', 'application/json');
  }
  if (idempotencyKey) {
    reqHeaders.set('Idempotency-Key', idempotencyKey);
  }

  const method = (rest.method ?? 'GET').toUpperCase();
  const isAction = method !== 'GET' && method !== 'HEAD';
  if (isAction) {
    activeActionRequests += 1;
    notifyActionListeners();
  }

  try {
    const res = await fetch(`${API_BASE}${path}`, {
      ...rest,
      headers: reqHeaders,
      credentials: 'include',
      cache: 'no-store',
    });

    let payload: Envelope<T> = {};
    try {
      payload = (await res.json()) as Envelope<T>;
    } catch {
      throw new ApiError(res.status || 500, 'NETWORK_ERROR', 'Gagal memproses respons server.');
    }

    if (!res.ok || payload.error) {
      throw new ApiError(
        res.status,
        payload.error?.code ?? 'REQUEST_FAILED',
        payload.error?.message ?? 'Permintaan gagal diproses.',
        payload.error?.details,
      );
    }

    return payload.data as T;
  } finally {
    if (isAction) {
      activeActionRequests = Math.max(0, activeActionRequests - 1);
      notifyActionListeners();
    }
  }
}
