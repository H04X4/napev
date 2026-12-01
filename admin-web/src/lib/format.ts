const int = new Intl.NumberFormat("ru-RU");
const compact = new Intl.NumberFormat("ru-RU", { notation: "compact", maximumFractionDigits: 1 });
const rub = new Intl.NumberFormat("ru-RU", { style: "currency", currency: "RUB", maximumFractionDigits: 0 });
const pct = new Intl.NumberFormat("ru-RU", { style: "percent", maximumFractionDigits: 1 });

export const formatInt = (n: number) => int.format(Math.round(n));
export const formatCompact = (n: number) => (Math.abs(n) >= 1_000_000 ? compact.format(n) : int.format(Math.round(n)));
export const formatRub = (n: number) => rub.format(n);
export const formatPct = (n: number) => pct.format(n);

export function formatDuration(sec: number) {
  if (!sec) return "—";
  const m = Math.floor(sec / 60);
  const s = Math.round(sec % 60);
  return m ? `${m} мин ${s} с` : `${s} с`;
}

const dayFmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "short" });
const dateTimeFmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

export const formatDay = (iso: string) => dayFmt.format(new Date(`${iso}T12:00:00`)).replace(".", "");
export const formatDateTime = (iso: string) => dateTimeFmt.format(new Date(iso));

const kopecksFmt = new Intl.NumberFormat("ru-RU", { style: "currency", currency: "RUB", minimumFractionDigits: 0, maximumFractionDigits: 2 });

/** 2500 → "25 ₽", 194 → "1,94 ₽". */
export const formatKopecks = (kopecks: number) => kopecksFmt.format(kopecks / 100);

const timeFmt = new Intl.DateTimeFormat("ru-RU", { hour: "2-digit", minute: "2-digit" });

/** "только что", "5 мин назад", "3 ч назад", later a date with time. */
export function formatAgo(iso: string, now = Date.now()) {
  const sec = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000));
  if (sec < 45) return "только что";
  const min = Math.round(sec / 60);
  if (min < 60) return `${min} мин назад`;
  const hours = Math.round(min / 60);
  if (hours < 12) return `${hours} ч назад`;
  const d = new Date(iso);
  if (new Date(now).toDateString() === d.toDateString()) return `сегодня в ${timeFmt.format(d)}`;
  return formatDateTime(iso);
}

export function plural(n: number, one: string, few: string, many: string) {
  const mod10 = n % 10;
  const mod100 = n % 100;
  if (mod10 === 1 && mod100 !== 11) return one;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)) return few;
  return many;
}

/** Relative change vs the previous period, or null when there is nothing to compare with. */
export function delta(value: number, previous: number): number | null {
  if (!previous) return null;
  return (value - previous) / previous;
}
