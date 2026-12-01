import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "../../api/client";
import type { SystemStatus } from "../../api/types";
import { IconAlert, IconRefresh } from "../../components/Icons";
import { formatAgo } from "../../lib/format";
import { StatusBadge } from "./shared";

const SERVICE_NAMES: Record<string, string> = {
  gateway: "Gateway (вход API)",
  auth: "Авторизация",
  billing: "Оплата и лимиты",
  generation: "Генерация песен",
  analytics: "Аналитика",
  notify: "Уведомления и рассылки",
};

const INFO_NAMES: Record<string, string> = {
  music_provider: "музыка",
  lyrics_provider: "текст",
  payment_provider: "оплата",
};

export function Services() {
  const [data, setData] = useState<SystemStatus | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);

  const load = useCallback(() => {
    setLoading(true);
    api
      .system()
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((e) => setError(e instanceof ApiError ? e.message : "Не удалось проверить сервисы"))
      .finally(() => setLoading(false));
  }, []);

  useEffect(load, [load]);

  return (
    <section className={`card ${loading && !data ? "loading" : ""}`}>
      <div className="card-head">
        <div>
          <h2 className="card-title">Сервисы</h2>
          <div className="card-sub">
            {data ? (data.ok ? "Все сервисы отвечают" : "Есть проблемы — см. строки с ошибкой") : "Проверяем…"}
            {data && ` · ${formatAgo(data.checked_at)}`}
          </div>
        </div>
        <button type="button" className="btn btn-secondary" onClick={load} disabled={loading}>
          <IconRefresh width={16} height={16} />
          {loading ? "Проверяем…" : "Обновить"}
        </button>
      </div>
      {error && (
        <div className="banner banner-error" role="alert">
          <IconAlert width={18} height={18} /> {error}
        </div>
      )}
      {data && (
        <div className="row-list">
          {data.services.map((s) => (
            <div className="row service-row" key={s.name}>
              <div className="row-main">
                <div className="row-title">{SERVICE_NAMES[s.name] ?? s.name}</div>
                <div className="row-sub wrap">
                  {s.error
                    ? s.error
                    : [
                        ...Object.entries(s.info ?? {}).map(([k, v]) => `${INFO_NAMES[k] ?? k}: ${v}`),
                        s.name === "gateway" ? "принимает запросы приложения и админки" : `${s.latency_ms} мс`,
                      ].join(" · ")}
                </div>
              </div>
              <StatusBadge ok={s.ok} />
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
