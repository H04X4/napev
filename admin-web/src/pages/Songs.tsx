import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "../api/client";
import type { AdminSongs, SongStatus } from "../api/types";
import { Empty, Segmented, useToast } from "../components/Controls";
import { IconAlert, IconCheck, IconClock } from "../components/Icons";
import { PageHead } from "../layout/Shell";
import { formatDateTime, formatDuration } from "../lib/format";
import { useCatalogNames } from "../lib/useCatalogNames";

type Filter = "" | "active" | SongStatus;

const FILTERS: { value: Filter; label: string }[] = [
  { value: "", label: "Все" },
  { value: "active", label: "В работе" },
  { value: "ready", label: "Готовые" },
  { value: "failed", label: "Ошибки" },
];

// Status always pairs color with an icon and a word.
function StatusChip({ status }: { status: SongStatus }) {
  switch (status) {
    case "ready":
      return (
        <span className="chip chip-good">
          <IconCheck /> Готова
        </span>
      );
    case "failed":
      return (
        <span className="chip chip-bad">
          <IconAlert /> Ошибка
        </span>
      );
    case "writing_lyrics":
      return (
        <span className="chip chip-warn">
          <IconClock /> Пишем текст
        </span>
      );
    case "composing":
      return (
        <span className="chip chip-warn">
          <IconClock /> Музыка
        </span>
      );
    default:
      return (
        <span className="chip">
          <IconClock /> В очереди
        </span>
      );
  }
}

export function Songs() {
  const [filter, setFilter] = useState<Filter>("");
  const [data, setData] = useState<AdminSongs | null>(null);
  const [error, setError] = useState<string | null>(null);
  const names = useCatalogNames();
  const toast = useToast();

  const load = useCallback(() => {
    api
      .songs(100, filter)
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((e) => setError(e instanceof ApiError ? e.message : "Не удалось загрузить"));
  }, [filter]);

  useEffect(() => {
    load();
    const timer = window.setInterval(load, 10_000);
    return () => window.clearInterval(timer);
  }, [load]);

  const q = data?.queue;
  return (
    <>
      <PageHead title="Генерации" subtitle="Очередь и последние песни. Тексты и имена скрыты — здесь только статистика.">
          <Segmented label="Статус" value={filter} options={FILTERS} onChange={setFilter} />
      </PageHead>

      {error && (
        <div className="banner banner-error" role="alert" style={{ marginBottom: 16 }}>
          <IconAlert width={18} height={18} /> {error}
        </div>
      )}

      {q && (
        <div className="grid grid-kpi" style={{ marginBottom: 16 }}>
          <QueueTile label="В очереди" value={q.queued} />
          <QueueTile label="Пишем текст" value={q.writing_lyrics} />
          <QueueTile label="Создаём музыку" value={q.composing} />
          <QueueTile label="Готово за сутки" value={q.ready_today} />
          <QueueTile label="Ошибок за сутки" value={q.failed_today} />
        </div>
      )}

      <section className="card">
        {!data ? (
          <Empty title="Загружаем…" />
        ) : data.items.length === 0 ? (
          <Empty title="Песен с таким статусом нет" />
        ) : (
          <div className="table-wrap">
            <table className="data cards">
              <thead>
                <tr>
                  <th>Создана</th>
                  <th>Статус</th>
                  <th>Повод</th>
                  <th>Жанр</th>
                  <th>Голос</th>
                  <th>Текст</th>
                  <th>Оплата</th>
                  <th className="num">Длительность</th>
                  <th>Пользователь</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((s) => (
                  <tr key={s.id} title={s.error || undefined}>
                    <td className="tabular" data-label="Создана">{formatDateTime(s.created_at)}</td>
                    <td data-label="Статус">
                      <StatusChip status={s.status} />
                    </td>
                    <td data-label="Повод">
                      {names(s.occasion).emoji} {names(s.occasion).title}
                    </td>
                    <td data-label="Жанр">{names(s.genre).title}</td>
                    <td data-label="Голос">{names(s.voice).title}</td>
                    <td className="muted" data-label="Текст">{s.lyrics_source === "user" ? "Свой" : "ИИ"}</td>
                    <td data-label="Оплата">
                      {s.quota_source === "paid" ? (
                        <span className="chip chip-accent">Пакет</span>
                      ) : s.quota_source === "test" ? (
                        <span className="chip chip-warn">Тест</span>
                      ) : (
                        <span className="chip">Бесплатно</span>
                      )}
                    </td>
                    <td className="num" data-label="Длительность">{formatDuration(s.duration_sec)}</td>
                    <td data-label="Пользователь">
                      <button
                        type="button"
                        className="btn btn-plain tabular"
                        style={{ minHeight: 28, fontWeight: 500 }}
                        title="Скопировать ID — пригодится, чтобы начислить песни"
                        onClick={() => navigator.clipboard?.writeText(s.user_id).then(() => toast("ID пользователя скопирован"))}
                      >
                        {s.user_id.slice(0, 8)}…
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </>
  );
}

function QueueTile({ label, value }: { label: string; value: number }) {
  return (
    <div className="card stat">
      <div className="stat-label">{label}</div>
      <div className="stat-value">{value}</div>
    </div>
  );
}
