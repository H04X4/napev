export interface Admin {
  id: string;
  email: string;
  name: string;
}

export interface AdminSession {
  access_token: string;
  expires_at: string;
  admin: Admin;
}

export interface KPI {
  value: number;
  previous: number;
}

export interface Overview {
  period: { from: string; to: string; days: number };
  timezone: string;
  kpis: {
    new_users: KPI;
    active_users: KPI;
    songs_requested: KPI;
    songs_ready: KPI;
    success_rate: KPI;
    revenue_rub: KPI;
    purchases: KPI;
    paying_users: KPI;
    conversion: KPI;
    arppu_rub: KPI;
    paid_share: KPI;
    avg_ready_sec: KPI;
  };
  series: DayPoint[];
  occasions: Bucket[];
  genres: Bucket[];
  moods: Bucket[];
  voices: Bucket[];
  providers: Bucket[];
  hour_of_day: Bucket[];
  funnel: { key: string; label: string; count: number }[];
  quota_blocked: number;
  generated_at: string;
}

export interface DayPoint {
  date: string;
  new_users: number;
  active_users: number;
  songs: number;
  songs_ready: number;
  songs_failed: number;
  free_songs: number;
  paid_songs: number;
  revenue_rub: number;
  purchases: number;
}

export interface Bucket {
  key: string;
  count: number;
}

export interface Settings {
  free_daily_limit: number;
  timezone: string;
  updated_at?: string;
}

export interface Package {
  id: string;
  title: string;
  description: string;
  generations: number;
  price_kopecks: number;
  price_label?: string;
  badge: string;
  active: boolean;
  sort: number;
}

export interface Pricing {
  settings: Settings;
  packages: Package[];
  payment_provider: string;
}

export interface Purchase {
  id: string;
  user_id: string;
  title: string;
  generations: number;
  amount_kopecks: number;
  amount_label: string;
  status: "pending" | "succeeded" | "canceled";
  provider: string;
  created_at: string;
  paid_at?: string;
  is_test?: boolean;
  /** How the payment was confirmed. */
  confirmed_by?: "notification" | "history" | "provider";
  operation_id?: string;
  /** Charged from the buyer. */
  paid_kopecks?: number;
  /** Reached the wallet, after the provider's commission. */
  received_kopecks?: number;
}

export type CatalogKind = "occasion" | "genre" | "voice" | "mood";

export interface CatalogItem {
  id: string;
  kind: CatalogKind;
  slug: string;
  title: string;
  subtitle: string;
  emoji: string;
  prompt_hint: string;
  color_from: string;
  color_to: string;
  sort: number;
  active: boolean;
}

export interface Catalog {
  occasions: CatalogItem[];
  genres: CatalogItem[];
  voices: CatalogItem[];
  moods: CatalogItem[];
}

export type SongStatus = "queued" | "writing_lyrics" | "composing" | "ready" | "failed";

export interface AdminSong {
  id: string;
  user_id: string;
  status: SongStatus;
  occasion: string;
  genre: string;
  voice: string;
  mood: string;
  lyrics_source: "ai" | "user";
  quota_source: "free" | "paid" | "test";
  duration_sec: number;
  error?: string;
  created_at: string;
  completed_at?: string;
}

export interface AdminSongs {
  queue: { queued: number; writing_lyrics: number; composing: number; ready_today: number; failed_today: number };
  items: AdminSong[];
}

export interface SystemStatus {
  ok: boolean;
  checked_at: string;
  services: { name: string; ok: boolean; latency_ms: number; error?: string; info?: Record<string, string> }[];
}

export interface ProviderStatus {
  provider: "yookassa" | "yoomoney" | "disabled";
  ready: boolean;
  message: string;
  yoomoney?: YooMoneyStatus;
}

export interface YooMoneyAccount {
  number: string;
  balance_kopecks: number;
  status: "anonymous" | "named" | "identified" | string;
  type: "personal" | "professional" | string;
}

export type YooMoneyKeyName = "wallet" | "client_id" | "client_secret" | "access_token" | "notification_secret";

export interface YooMoneyKeyState {
  set: boolean;
  /** panel: entered in the admin panel; server: from the service environment. */
  source?: "panel" | "server";
  /** Only for the wallet number and client_id. */
  value?: string;
  /** Last characters of a stored secret. */
  hint?: string;
}

/** A missing key is kept; an empty string removes the value entered in the panel. */
export type YooMoneyKeysInput = Partial<Record<YooMoneyKeyName, string>>;

export interface YooMoneyStatus {
  keys: Record<YooMoneyKeyName, YooMoneyKeyState>;
  app_configured: boolean;
  redirect_uri: string;
  scope: string;

  wallet?: string;
  history_access: boolean;
  account?: YooMoneyAccount;
  account_error?: string;

  notification_url: string;
  notification_settings_url: string;
  notification_secret_set: boolean;
  last_notification_at?: string;
  last_test_notification_at?: string;
  last_bad_signature_at?: string;

  auto_check_every_sec: number;
  last_auto_check_at?: string;
  last_auto_check_error?: string;
  pending_purchases: number;
}

export interface ConnectRequest {
  url: string;
  action: string;
  fields: Record<string, string>;
}

export type PaymentEventResult = "credited" | "ignored" | "rejected" | "pending" | "ok" | "error";

export interface PaymentEvent {
  id: number;
  provider: string;
  kind: "notification" | "test_notification" | "bad_signature" | "auto_check" | "manual_check" | "status_check" | "wallet";
  result: PaymentEventResult;
  purchase_id?: string;
  operation_id?: string;
  amount_kopecks?: number;
  message: string;
  created_at: string;
}

export interface SyncResult {
  checked: number;
  credited: number;
  expired: number;
  message: string;
}

export interface CheckResult {
  purchase: Purchase;
  paid: boolean;
  message: string;
  paid_credits: number;
}

export interface TestSongRequest {
  occasion: string;
  genre: string;
  voice: string;
  mood: string;
  recipient_name: string;
  details: string;
  custom_lyrics: string;
}

export interface TestSong {
  id: string;
  status: SongStatus;
  occasion: string;
  genre: string;
  voice: string;
  mood: string;
  recipient_name: string;
  title: string;
  lyrics: string;
  audio_url: string;
  duration_sec: number;
  error?: string;
  created_at: string;
  completed_at?: string;
}

export interface TestPurchase extends Purchase {
  is_test: boolean;
  confirmation_url?: string;
  /** Paid songs on the admin's own balance, where test purchases are credited. */
  paid_credits?: number;
}

export type BroadcastAction = "" | "create" | "paywall" | "library";

export interface Broadcast {
  id: string;
  title: string;
  body: string;
  action: BroadcastAction;
  /** People who could receive it when it was sent. */
  audience: number;
  delivered: number;
  opened: number;
  created_at: string;
}

export interface NotificationsOverview {
  audience: { subscribers: number; push_enabled: number; active_7d: number };
  broadcasts: Broadcast[];
  automatic: { kind: "song_ready" | "song_failed" | "payment_succeeded" | string; sent: number; opened: number }[];
}
