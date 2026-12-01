import { useEffect, useRef, type ReactNode } from "react";
import { useToast } from "../../components/Controls";
import { IconAlert, IconCheck, IconClock, IconCopy } from "../../components/Icons";

export function StatusBadge({ ok, okText = "Работает", badText = "Ошибка" }: { ok: boolean; okText?: string; badText?: string }) {
  return ok ? (
    <span className="chip chip-good">
      <IconCheck /> {okText}
    </span>
  ) : (
    <span className="chip chip-bad">
      <IconAlert /> {badText}
    </span>
  );
}

export function WaitBadge({ children }: { children: ReactNode }) {
  return (
    <span className="chip chip-warn">
      <IconClock /> {children}
    </span>
  );
}

/** A value that has to be pasted somewhere else, with a copy button that fits a thumb. */
export function CopyField({ value, label }: { value: string; label: string }) {
  const toast = useToast();
  const copy = () => {
    const done = () => toast("Скопировано");
    if (navigator.clipboard?.writeText) {
      navigator.clipboard.writeText(value).then(done, () => toast("Не удалось скопировать — выделите текст вручную"));
    } else {
      toast("Выделите текст и скопируйте вручную");
    }
  };
  return (
    <div className="copy-field">
      <code className="copy-value" aria-label={label}>
        {value}
      </code>
      <button type="button" className="btn btn-secondary copy-btn" onClick={copy} aria-label={`Скопировать: ${label}`}>
        <IconCopy width={16} height={16} />
        <span className="copy-btn-label">Копировать</span>
      </button>
    </div>
  );
}

/** A two-column list of facts: label on the left, value on the right. */
export function Facts({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="facts">
      {items.map(([label, value]) => (
        <div className="fact" key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

/** Runs fn every ms while enabled and the tab is visible. */
export function usePolling(fn: () => void, ms: number, enabled = true) {
  const saved = useRef(fn);
  saved.current = fn;
  useEffect(() => {
    if (!enabled) return;
    const id = window.setInterval(() => {
      if (document.visibilityState === "visible") saved.current();
    }, ms);
    return () => window.clearInterval(id);
  }, [ms, enabled]);
}

/** Calls fn when the admin comes back to this tab (e.g. from YooMoney). */
export function useOnReturn(fn: () => void) {
  const saved = useRef(fn);
  saved.current = fn;
  useEffect(() => {
    const onVisible = () => {
      if (document.visibilityState === "visible") saved.current();
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => document.removeEventListener("visibilitychange", onVisible);
  }, []);
}

export function readStored(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function writeStored(key: string, value: string | null) {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    /* storage unavailable: nothing to remember */
  }
}
