import { useEffect, useState } from "react";
import { api, ApiError } from "../api/client";
import type { Overview } from "../api/types";
import { BarList, ChartCard, ColumnChart, Funnel, LineChart, SplitBar, StatTile } from "../charts/Charts";
import { Empty, Segmented } from "../components/Controls";
import { IconAlert } from "../components/Icons";
import { PageHead } from "../layout/Shell";
import { delta, formatDay, formatDuration, formatInt, formatPct, formatRub, plural } from "../lib/format";
import { useCatalogNames } from "../lib/useCatalogNames";

const PERIODS = [
  { value: 7, label: "7 дней" },
  { value: 30, label: "30 дней" },
  { value: 90, label: "90 дней" },
];

export function Dashboard() {
  const [days, setDays] = useState(30);
  const [data, setData] = useState<Overview | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const names = useCatalogNames();

  useEffect(() => {
    const ctrl = new AbortController();
    setLoading(true);
    api
      .overview(days, ctrl.signal)
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((e) => {
        if ((e as Error).name !== "AbortError") setError(e instanceof ApiError ? e.message : "Не удалось загрузить данные");
      })
      .finally(() => !ctrl.signal.aborted && setLoading(false));
    return () => ctrl.abort();
  }, [days]);

  const updated = data ? new Date(data.generated_at).toLocaleTimeString("ru-RU", { hour: "2-digit", minute: "2-digit" }) : "";

  return (
    <>
      <PageHead title="Обзор" subtitle={data ? `Время: Москва · обновлено в ${updated}` : "Аналитика приложения"}>
        <Segmented label="Период" value={days} options={PERIODS} onChange={setDays} />
      </PageHead>

      {error && (
        <div className="banner banner-error" role="alert" style={{ marginBottom: 16 }}>
          <IconAlert width={18} height={18} />
          <div>{error}</div>
        </div>
      )}

      {!data && !error && <Empty title="Загружаем аналитику…" />}
      {data && <Report data={data} loading={loading} names={names} />}
    </>
  );
}

function Report({ data, loading, names }: { data: Overview; loading: boolean; names: ReturnType<typeof useCatalogNames> }) {
  const k = data.kpis;
  const labels = data.series.map((p) => formatDay(p.date));
  const revenueDelta = delta(k.revenue_rub.value, k.revenue_rub.previous);
  const isEmpty = k.songs_requested.value === 0 && k.new_users.value === 0;

  return (
    <div className={`stack ${loading ? "loading" : ""}`} aria-busy={loading}>
      {isEmpty && (
        <div className="banner">
          <IconAlert width={18} height={18} />
          <div>
            За этот период событий нет. Данные появятся, когда люди начнут входить в приложение и создавать песни.
          </div>
        </div>
      )}

      <div className="hero">
        <section className="card">
          <div className="stat-label">Выручка за {data.period.days} {plural(data.period.days, "день", "дня", "дней")}</div>
          <div className="hero-figure">{formatRub(k.revenue_rub.value)}</div>
          <div className="stat-foot" style={{ marginBottom: 14 }}>
            {revenueDelta === null ? (
              <span className="muted">нет данных за прошлый период</span>
            ) : (
              <span className={`delta ${revenueDelta >= 0 ? "delta-good" : "delta-bad"}`}>
                {revenueDelta >= 0 ? "+" : ""}
                {formatPct(revenueDelta)} <span className="muted">к прошлому периоду</span>
              </span>
            )}
          </div>
          <div className="row-list">
            <MiniRow label="Оплат пакетов" value={formatInt(k.purchases.value)} />
            <MiniRow label="Платящих пользователей" value={formatInt(k.paying_users.value)} />
            <MiniRow label="Средний чек на платящего" value={formatRub(k.arppu_rub.value)} />
            <MiniRow label="Упёрлись в бесплатный лимит" value={formatInt(data.quota_blocked)} />
          </div>
        </section>
        <ChartCard
          title="Выручка по дням"
          subtitle="₽, оплаченные пакеты"
          loading={loading}
          table={{ columns: ["День", "Выручка", "Оплат"], rows: data.series.map((p) => [formatDay(p.date), formatRub(p.revenue_rub), p.purchases]) }}
        >
          <ColumnChart
            ariaLabel="Выручка по дням"
            labels={labels}
            series={[{ key: "revenue", label: "Выручка", color: "var(--series-1)" }]}
            values={[data.series.map((p) => p.revenue_rub)]}
            format={(n) => formatRub(n)}
            height={250}
          />
        </ChartCard>
      </div>

      <div className="grid grid-kpi">
        <StatTile label="Новые пользователи" value={formatInt(k.new_users.value)} current={k.new_users.value} previous={k.new_users.previous} />
        <StatTile label="Активные пользователи" value={formatInt(k.active_users.value)} current={k.active_users.value} previous={k.active_users.previous} />
        <StatTile label="Песен заказано" value={formatInt(k.songs_requested.value)} current={k.songs_requested.value} previous={k.songs_requested.previous} />
        <StatTile label="Успешных генераций" value={formatPct(k.success_rate.value)} current={k.success_rate.value} previous={k.success_rate.previous} />
        <StatTile label="Конверсия в оплату" value={formatPct(k.conversion.value)} current={k.conversion.value} previous={k.conversion.previous} />
        <StatTile label="Доля платных песен" value={formatPct(k.paid_share.value)} current={k.paid_share.value} previous={k.paid_share.previous} />
        <StatTile
          label="Среднее время создания"
          value={formatDuration(k.avg_ready_sec.value)}
          current={k.avg_ready_sec.value}
          previous={k.avg_ready_sec.previous}
          upIsGood={false}
        />
      </div>

      <div className="grid grid-2">
        <ChartCard
          title="Песни по дням"
          subtitle="Бесплатные и из пакетов"
          loading={loading}
          legend={[
            { key: "free", label: "Бесплатные", color: "var(--series-1)" },
            { key: "paid", label: "Из пакетов", color: "var(--series-2)" },
          ]}
          table={{
            columns: ["День", "Бесплатные", "Из пакетов", "Готово", "Ошибки"],
            rows: data.series.map((p) => [formatDay(p.date), p.free_songs, p.paid_songs, p.songs_ready, p.songs_failed]),
          }}
        >
          <ColumnChart
            ariaLabel="Песни по дням: бесплатные и из пакетов"
            labels={labels}
            series={[
              { key: "free", label: "Бесплатные", color: "var(--series-1)" },
              { key: "paid", label: "Из пакетов", color: "var(--series-2)" },
            ]}
            values={[data.series.map((p) => p.free_songs), data.series.map((p) => p.paid_songs)]}
          />
        </ChartCard>

        <ChartCard
          title="Новые пользователи"
          subtitle="Регистрации через VK ID и Яндекс ID"
          loading={loading}
          table={{ columns: ["День", "Новые", "Активные"], rows: data.series.map((p) => [formatDay(p.date), p.new_users, p.active_users]) }}
        >
          <LineChart
            ariaLabel="Новые пользователи по дням"
            labels={labels}
            series={[{ key: "new", label: "Новые пользователи", color: "var(--series-1)" }]}
            values={[data.series.map((p) => p.new_users)]}
          />
        </ChartCard>
      </div>

      <div className="grid grid-2">
        <ChartCard
          title="Поводы"
          subtitle="Для чего заказывают песни"
          loading={loading}
          table={{ columns: ["Повод", "Песен"], rows: data.occasions.map((b) => [names(b.key).title, b.count]) }}
        >
          {data.occasions.length ? (
            <BarList items={data.occasions.map((b) => ({ key: b.key, label: names(b.key).title, emoji: names(b.key).emoji, value: b.count }))} />
          ) : (
            <Empty title="Пока нет песен" />
          )}
        </ChartCard>

        <ChartCard
          title="Жанры"
          subtitle="Какое звучание выбирают"
          loading={loading}
          table={{ columns: ["Жанр", "Песен"], rows: data.genres.map((b) => [names(b.key).title, b.count]) }}
        >
          {data.genres.length ? (
            <BarList items={data.genres.map((b) => ({ key: b.key, label: names(b.key).title, emoji: names(b.key).emoji, value: b.count }))} />
          ) : (
            <Empty title="Пока нет песен" />
          )}
        </ChartCard>
      </div>

      <div className="grid grid-2">
        <ChartCard
          title="Воронка"
          subtitle="Устройства до входа, пользователи после"
          loading={loading}
          table={{ columns: ["Шаг", "Количество"], rows: data.funnel.map((f) => [f.label, f.count]) }}
        >
          <Funnel steps={data.funnel} />
        </ChartCard>

        <div className="stack">
          <ChartCard
            title="Способ входа"
            subtitle="Новые регистрации"
            loading={loading}
            table={{ columns: ["Провайдер", "Регистраций"], rows: data.providers.map((b) => [names(b.key).title, b.count]) }}
          >
            {data.providers.length ? (
              <SplitBar
                parts={data.providers.slice(0, 3).map((b, i) => ({
                  key: b.key,
                  label: names(b.key).title,
                  value: b.count,
                  color: ["var(--series-1)", "var(--series-2)", "var(--series-3)"][i],
                }))}
              />
            ) : (
              <Empty title="Регистраций пока нет" />
            )}
          </ChartCard>
          <ChartCard
            title="Настроение и голос"
            loading={loading}
            table={{
              columns: ["Вариант", "Песен"],
              rows: [...data.moods, ...data.voices].map((b) => [names(b.key).title, b.count]),
            }}
          >
            <BarList items={data.moods.slice(0, 4).map((b) => ({ key: b.key, label: names(b.key).title, emoji: names(b.key).emoji, value: b.count }))} />
          </ChartCard>
        </div>
      </div>

      <ChartCard
        title="Когда создают песни"
        subtitle={`Час суток, ${data.timezone === "Europe/Moscow" ? "московское время" : data.timezone}`}
        loading={loading}
        table={{ columns: ["Час", "Песен"], rows: data.hour_of_day.map((h) => [`${h.key}:00`, h.count]) }}
      >
        <ColumnChart
          ariaLabel="Песни по часам суток"
          labels={data.hour_of_day.map((h) => `${h.key}:00`)}
          series={[{ key: "songs", label: "Песен", color: "var(--series-1)" }]}
          values={[data.hour_of_day.map((h) => h.count)]}
          height={180}
        />
      </ChartCard>
    </div>
  );
}

function MiniRow({ label, value }: { label: string; value: string }) {
  return (
    <div className="row" style={{ padding: "9px 0" }}>
      <div className="row-main muted">{label}</div>
      <strong className="tabular">{value}</strong>
    </div>
  );
}
