import type {
  AdminSession,
  AdminSongs,
  Catalog,
  Broadcast,
  BroadcastAction,
  CatalogItem,
  CheckResult,
  ConnectRequest,
  Overview,
  NotificationsOverview,
  Package,
  PaymentEvent,
  Pricing,
  Purchase,
  ProviderStatus,
  Settings,
  SyncResult,
  SystemStatus,
  TestPurchase,
  TestSong,
  TestSongRequest,
  YooMoneyKeysInput,
} from "./types";

const BASE = (import.meta.env.VITE_API_BASE_URL as string | undefined)?.replace(/\/$/, "") ?? "";
const SESSION_KEY = "napev.admin.session";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

export function loadSession(): AdminSession | null {
  try {
    const raw = localStorage.getItem(SESSION_KEY);
    if (!raw) return null;
    const session = JSON.parse(raw) as AdminSession;
    if (new Date(session.expires_at).getTime() <= Date.now()) {
      localStorage.removeItem(SESSION_KEY);
      return null;
    }
    return session;
  } catch {
    return null;
  }
}

export function saveSession(session: AdminSession | null) {
  try {
    if (session) localStorage.setItem(SESSION_KEY, JSON.stringify(session));
    else localStorage.removeItem(SESSION_KEY);
  } catch {
    /* storage unavailable: the session lives only in memory */
  }
}

let onUnauthorized: () => void = () => {};
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

async function request<T>(method: string, path: string, body?: unknown, signal?: AbortSignal): Promise<T> {
  const session = loadSession();
  const headers: Record<string, string> = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (session) headers.Authorization = `Bearer ${session.access_token}`;

  let res: Response;
  try {
    res = await fetch(BASE + path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
      signal,
    });
  } catch (err) {
    if ((err as Error).name === "AbortError") throw err;
    throw new ApiError(0, "network", "Нет связи с сервером. Проверьте, что gateway запущен.");
  }

  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    const code = data?.error?.code ?? "error";
    const message = data?.error?.message ?? `Ошибка ${res.status}`;
    if (res.status === 401 && path !== "/v1/admin/auth/login") onUnauthorized();
    throw new ApiError(res.status, code, message);
  }
  return data as T;
}

export const api = {
  login: (email: string, password: string) =>
    request<AdminSession>("POST", "/v1/admin/auth/login", { email, password }),

  overview: (days: number, signal?: AbortSignal) =>
    request<Overview>("GET", `/v1/admin/analytics/overview?days=${days}`, undefined, signal),

  pricing: () => request<Pricing>("GET", "/v1/admin/billing/settings"),
  updateSettings: (s: Settings) => request<Settings>("PUT", "/v1/admin/billing/settings", s),
  createPackage: (p: Omit<Package, "id">) => request<Package>("POST", "/v1/admin/billing/packages", p),
  updatePackage: (p: Package) => request<Package>("PUT", `/v1/admin/billing/packages/${p.id}`, p),
  deletePackage: (id: string) => request<{ archived: boolean }>("DELETE", `/v1/admin/billing/packages/${id}`),
  grant: (userId: string, credits: number, reason: string) =>
    request<{ paid_credits: number }>("POST", "/v1/admin/billing/grants", { user_id: userId, credits, reason }),
  purchases: (limit = 20) => request<{ items: Purchase[] }>("GET", `/v1/admin/billing/purchases?limit=${limit}`),

  catalog: () => request<Catalog>("GET", "/v1/admin/catalog"),
  createCatalogItem: (item: Omit<CatalogItem, "id">) => request<CatalogItem>("POST", "/v1/admin/catalog", item),
  updateCatalogItem: (item: CatalogItem) => request<CatalogItem>("PUT", `/v1/admin/catalog/${item.id}`, item),
  deleteCatalogItem: (id: string) => request<void>("DELETE", `/v1/admin/catalog/${id}`),

  songs: (limit = 50, status = "") =>
    request<AdminSongs>("GET", `/v1/admin/songs?limit=${limit}${status ? `&status=${status}` : ""}`),

  notifications: () => request<NotificationsOverview>("GET", "/v1/admin/notifications"),
  sendBroadcast: (b: { title: string; body: string; action: BroadcastAction }) =>
    request<Broadcast>("POST", "/v1/admin/notifications/broadcasts", b),
  deleteBroadcast: (id: string) => request<void>("DELETE", `/v1/admin/notifications/broadcasts/${id}`),

  system: () => request<SystemStatus>("GET", "/v1/admin/system"),
  paymentProvider: () => request<ProviderStatus>("GET", "/v1/admin/billing/provider"),
  connectYooMoney: () => request<ConnectRequest>("POST", "/v1/admin/billing/yoomoney/connect"),
  disconnectYooMoney: () => request<void>("POST", "/v1/admin/billing/yoomoney/disconnect"),
  saveYooMoneyKeys: (keys: YooMoneyKeysInput) => request<void>("PUT", "/v1/admin/billing/yoomoney/keys", keys),
  syncYooMoney: () => request<SyncResult>("POST", "/v1/admin/billing/yoomoney/sync"),
  paymentEvents: (limit = 30) => request<{ items: PaymentEvent[] }>("GET", `/v1/admin/billing/payment-events?limit=${limit}`),
  checkPurchase: (id: string) => request<CheckResult>("POST", `/v1/admin/billing/purchases/${id}/check`),
  createTestPurchase: (packageId?: string, amountKopecks?: number) =>
    request<TestPurchase>("POST", "/v1/admin/billing/test-purchase", {
      ...(packageId ? { package_id: packageId } : {}),
      ...(amountKopecks ? { amount_kopecks: amountKopecks } : {}),
    }),
  testPurchase: (id: string) => request<TestPurchase>("GET", `/v1/admin/billing/test-purchase/${id}`),
  createTestSong: (req: TestSongRequest) => request<TestSong>("POST", "/v1/admin/songs/test", req),
  testSong: (id: string) => request<TestSong>("GET", `/v1/admin/songs/test/${id}`),
};
