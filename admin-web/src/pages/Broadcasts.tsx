import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "../api/client";
import type { Broadcast, BroadcastAction, NotificationsOverview } from "../api/types";
import { Empty, Segmented, useToast } from "../components/Controls";
import { BrandMark, IconAlert } from "../components/Icons";
import { PageHead } from "../layout/Shell";
import { formatDateTime, formatInt, formatPct, plural } from "../lib/format";

const ACTIONS: { value: BroadcastAction; label: string; hint: string }[] = [
  { value: "", label: "Приложение", hint: "Откроется главный экран" },
  { value: "create", label: "Новая песня", hint: "Откроется создание песни" },
  { value: "paywall", label: "Пакеты", hint: "Откроются пакеты песен" },
  { value: "library", label: "Мои песни", hint: "Откроется список песен" },
];

const TEMPLATES: { title: string; body: string; action: BroadcastAction }[] = [
  { title: "Скоро праздник? 🎉", body: "Подарите песню с именем и тёплыми словами — готово за пару минут.", action: "create" },
  { title: "Бесплатные песни ждут 🎶", body: "Сегодня снова доступны бесплатные песни. Порадуйте близких!", action: "create" },
  { title: "Пакет песен выгоднее", body: "Возьмите сразу несколько песен — пригодятся на все праздники.", action: "paywall" },
];

const AUTOMATIC: Record<string, { title: string; text: string }> = {
  song_ready: { title: "Песня готова", text: "Когда песня создана. Открывает песню." },
  song_failed: { title: "Песня не получилась", text: "Когда генерация сорвалась и попытка вернулась на баланс." },
  payment_succeeded: { title: "Оплата прошла", text: "Когда оплата подтверждена и песни зачислены." },
};

const TITLE_MAX = 60;
const BODY_MAX = 240;

export function Broadcasts() {
  const toast = useToast();
  const [data, setData] = useState<NotificationsOverview | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [action, setAction] = useState<BroadcastAction>("create");
  const [sending, setSending] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const load = useCallback(() => {
    api
      .notifications()
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((e) => setError(e instanceof ApiError ? e.message : "Не удалось загрузить рассылки"));
  }, []);

  useEffect(load, [load]);

  const audience = data?.audience.subscribers ?? 0;
  const canSend = title.trim() !== "" && body.trim() !== "" && !sending;

  const send = async () => {
    if (!canSend) return;
    const who = `${formatInt(audience)} ${plural(audience, "пользователю", "пользователям", "пользователям")}`;
    if (!window.confirm(`Отправить рассылку ${who}? Отменить отправку нельзя, но можно удалить сообщение из приложений.`)) return;
    setSending(true);
    setFormError(null);
    try {
      await api.sendBroadcast({ title: title.trim(), body: body.trim(), action });
      toast("Рассылка отправлена — телефоны получат её при следующей проверке");
      setTitle("");
      setBody("");
      load();
    } catch (e) {
      setFormError(e instanceof ApiError ? e.message : "Не удалось отправить");
    } finally {
      setSending(false);
    }
  };

  const remove = async (b: Broadcast) => {
    if (!window.confirm("Удалить рассылку? Она исчезнет из списка уведомлений в приложении у всех.")) return;
    try {
      await api.deleteBroadcast(b.id);
      toast("Рассылка удалена");
      load();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось удалить");
    }
  };

  const enabledShare = audience ? (data?.audience.push_enabled ?? 0) / audience : 0;

  return (
    <>
      <PageHead title="Рассылки" subtitle="Сообщения всем пользователям приложения и автоматические уведомления о песнях и оплате" />

      {error && (
        <div className="banner banner-error" role="alert" style={{ marginBottom: 16 }}>
          <IconAlert width={18} height={18} /> {error}
        </div>
      )}

      <div className="stack">
        <div className="grid grid-kpi">
          <div className={`card stat ${data ? "" : "loading"}`}>
            <div className="stat-label">Получат рассылку</div>
            <div className="stat-value tabular">{data ? formatInt(audience) : "—"}</div>
            <div className="stat-foot muted">входили в приложение</div>
          </div>
          <div className={`card stat ${data ? "" : "loading"}`}>
            <div className="stat-label">Разрешили уведомления</div>
            <div className="stat-value tabular">{data ? formatInt(data.audience.push_enabled) : "—"}</div>
            <div className="stat-foot muted">{data && audience ? `${formatPct(enabledShare)} — увидят на экране телефона` : "увидят на экране телефона"}</div>
          </div>
          <div className={`card stat ${data ? "" : "loading"}`}>
            <div className="stat-label">Активны за неделю</div>
            <div className="stat-value tabular">{data ? formatInt(data.audience.active_7d) : "—"}</div>
            <div className="stat-foot muted">открывали приложение</div>
          </div>
        </div>

        <div className="broadcast-grid">
          <section className="card">
            <div className="card-head">
              <div>
                <h2 className="card-title">Новая рассылка</h2>
                <div className="card-sub">Придёт уведомлением на телефон и останется в разделе «Уведомления» в приложении</div>
              </div>
            </div>

            <div className="template-row" role="group" aria-label="Шаблоны">
              {TEMPLATES.map((t) => (
                <button
                  key={t.title}
                  type="button"
                  className="template-chip"
                  onClick={() => {
                    setTitle(t.title);
                    setBody(t.body);
                    setAction(t.action);
                  }}
                >
                  {t.title}
                </button>
              ))}
            </div>

            <form
              className="stack"
              onSubmit={(e) => {
                e.preventDefault();
                send();
              }}
            >
              <label className="field">
                <span className="field-row">
                  <span className="field-label">Заголовок</span>
                  <span className={`counter ${title.length > TITLE_MAX ? "text-bad" : ""}`}>
                    {title.length}/{TITLE_MAX}
                  </span>
                </span>
                <input className="input" value={title} maxLength={TITLE_MAX} onChange={(e) => setTitle(e.target.value)} placeholder="Например: Скоро 8 Марта 🌷" />
              </label>
              <label className="field">
                <span className="field-row">
                  <span className="field-label">Текст</span>
                  <span className="counter">
                    {body.length}/{BODY_MAX}
                  </span>
                </span>
                <textarea className="input" rows={4} value={body} maxLength={BODY_MAX} onChange={(e) => setBody(e.target.value)} placeholder="Коротко и по делу: что предлагаете и почему сейчас" />
              </label>
              <div className="field">
                <span className="field-label">По нажатию</span>
                <Segmented label="Что откроется по нажатию" value={action} options={ACTIONS.map((a) => ({ value: a.value, label: a.label }))} onChange={setAction} />
                <span className="field-hint">{ACTIONS.find((a) => a.value === action)?.hint}</span>
              </div>

              {formError && (
                <div className="banner banner-error" role="alert">
                  <IconAlert width={18} height={18} />
                  <div>{formError}</div>
                </div>
              )}

              <button type="submit" className="btn btn-primary btn-large" disabled={!canSend}>
                {sending ? "Отправляем…" : `Отправить ${data ? `${formatInt(audience)} ${plural(audience, "пользователю", "пользователям", "пользователям")}` : ""}`}
              </button>
              <div className="field-hint">
                Уведомление приходит, когда телефон проверяет новости — обычно в течение 15 минут, а при открытом приложении сразу.
              </div>
            </form>
          </section>

          <section className="card preview-card" aria-label="Как это выглядит">
            <div className="card-sub" style={{ marginBottom: 12 }}>
              Так увидят на телефоне
            </div>
            <div className="phone">
              <div className="phone-time" aria-hidden="true">
                12:30
              </div>
              <div className="phone-notification">
                <div className="phone-app">
                  <BrandMark className="phone-icon" />
                  <span>Напев на праздник</span>
                  <span className="phone-dot">·</span>
                  <span>сейчас</span>
                </div>
                <div className="phone-title">{title.trim() || "Заголовок рассылки"}</div>
                <div className="phone-body">{body.trim() || "Текст сообщения появится здесь"}</div>
              </div>
            </div>
          </section>
        </div>

        <div className="broadcast-grid">
          <section className={`card ${data ? "" : "loading"}`}>
            <div className="card-head">
              <div>
                <h2 className="card-title">Отправленные</h2>
                <div className="card-sub">Доставлено — телефон забрал сообщение, открыли — нажали на него</div>
              </div>
            </div>
            {data && data.broadcasts.length === 0 ? (
              <Empty title="Рассылок ещё не было">Первая появится здесь со статистикой доставки и открытий.</Empty>
            ) : (
              <ul className="broadcast-list">
                {(data?.broadcasts ?? []).map((b) => {
                  const openRate = b.delivered ? b.opened / b.delivered : 0;
                  return (
                    <li key={b.id} className="broadcast-item">
                      <div className="broadcast-main">
                        <div className="row-title">{b.title}</div>
                        <div className="broadcast-body">{b.body}</div>
                        <div className="broadcast-meta">
                          {formatDateTime(b.created_at)} · {ACTIONS.find((a) => a.value === b.action)?.label ?? "Приложение"}
                        </div>
                        <div className="broadcast-stats">
                          <div className="meter" aria-hidden="true">
                            <span style={{ width: `${b.audience ? Math.min(100, (b.delivered / b.audience) * 100) : 0}%` }} />
                          </div>
                          <span className="tabular">
                            доставлено {formatInt(b.delivered)} из {formatInt(b.audience)} · открыли {formatInt(b.opened)}
                            {b.delivered ? ` (${formatPct(openRate)})` : ""}
                          </span>
                        </div>
                      </div>
                      <button type="button" className="btn btn-danger btn-small" onClick={() => remove(b)}>
                        Удалить
                      </button>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>

          <section className={`card ${data ? "" : "loading"}`}>
            <div className="card-head">
              <div>
                <h2 className="card-title">Автоматические</h2>
                <div className="card-sub">Приходят сами, за последние 7 дней</div>
              </div>
            </div>
            <div className="row-list">
              {Object.entries(AUTOMATIC).map(([kind, info]) => {
                const stats = data?.automatic.find((a) => a.kind === kind);
                return (
                  <div className="row" key={kind}>
                    <div className="row-main">
                      <div className="row-title">{info.title}</div>
                      <div className="row-sub wrap">{info.text}</div>
                    </div>
                    <div className="auto-stats tabular">
                      <strong>{formatInt(stats?.sent ?? 0)}</strong>
                      <span>открыли {formatInt(stats?.opened ?? 0)}</span>
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        </div>
      </div>
    </>
  );
}
