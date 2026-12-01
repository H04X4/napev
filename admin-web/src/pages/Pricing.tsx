import { useEffect, useState } from "react";
import { api, ApiError } from "../api/client";
import type { Package, Pricing as PricingData, Purchase } from "../api/types";
import { Empty, Sheet, Stepper, Toggle, useToast } from "../components/Controls";
import { IconAlert, IconPlus } from "../components/Icons";
import { PageHead } from "../layout/Shell";
import { formatDateTime, formatRub, plural } from "../lib/format";

const TIMEZONES = ["Europe/Kaliningrad", "Europe/Moscow", "Europe/Samara", "Asia/Yekaterinburg", "Asia/Omsk", "Asia/Novosibirsk", "Asia/Krasnoyarsk", "Asia/Irkutsk", "Asia/Yakutsk", "Asia/Vladivostok", "Asia/Magadan", "Asia/Kamchatka"];

const emptyPackage: Package = { id: "", title: "", description: "", generations: 3, price_kopecks: 2500, badge: "", active: true, sort: 100 };

export function Pricing() {
  const toast = useToast();
  const [data, setData] = useState<PricingData | null>(null);
  const [limit, setLimit] = useState(2);
  const [timezone, setTimezone] = useState("Europe/Moscow");
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [editing, setEditing] = useState<Package | null>(null);
  const [purchases, setPurchases] = useState<Purchase[]>([]);

  const load = () =>
    api
      .pricing()
      .then((d) => {
        setData(d);
        setLimit(d.settings.free_daily_limit);
        setTimezone(d.settings.timezone);
      })
      .catch((e) => setError(e instanceof ApiError ? e.message : "Не удалось загрузить"));

  useEffect(() => {
    load();
    api.purchases(20).then((r) => setPurchases(r.items)).catch(() => {});
  }, []);

  const settingsDirty = data && (limit !== data.settings.free_daily_limit || timezone !== data.settings.timezone);

  const saveSettings = async () => {
    setSaving(true);
    try {
      const s = await api.updateSettings({ free_daily_limit: limit, timezone });
      setData((d) => (d ? { ...d, settings: s } : d));
      toast("Лимит сохранён — действует сразу");
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось сохранить");
    } finally {
      setSaving(false);
    }
  };

  const togglePackage = async (p: Package) => {
    try {
      await api.updatePackage({ ...p, active: !p.active });
      toast(p.active ? "Пакет скрыт из приложения" : "Пакет снова в продаже");
      load();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось сохранить");
    }
  };

  return (
    <>
      <PageHead title="Тарифы и лимиты" subtitle="Изменения применяются сразу: приложение получает их при следующем открытии экрана." />

      {error && (
        <div className="banner banner-error" role="alert" style={{ marginBottom: 16 }}>
          <IconAlert width={18} height={18} /> {error}
        </div>
      )}

      <div className="grid grid-2">
        <section className="card">
          <div className="card-head">
            <div>
              <h2 className="card-title">Бесплатные песни</h2>
              <div className="card-sub">Сколько песен в день человек создаёт без оплаты</div>
            </div>
          </div>
          <div className="stack">
            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 16, flexWrap: "wrap" }}>
              <div>
                <div style={{ fontSize: 22, fontWeight: 700 }}>
                  {limit} {plural(limit, "песня", "песни", "песен")} в день
                </div>
                <div className="field-hint">0 — только платные пакеты</div>
              </div>
              <Stepper label="Бесплатных песен в день" value={limit} min={0} max={50} onChange={setLimit} />
            </div>
            <label className="field">
              <span className="field-label">Когда обновляется лимит</span>
              <select className="input" value={timezone} onChange={(e) => setTimezone(e.target.value)}>
                {TIMEZONES.map((tz) => (
                  <option key={tz} value={tz}>
                    В полночь · {tz.replace("_", " ")}
                  </option>
                ))}
              </select>
            </label>
            <div>
              <button type="button" className="btn btn-primary" disabled={!settingsDirty || saving} onClick={saveSettings}>
                {saving ? "Сохраняем…" : "Сохранить лимит"}
              </button>
            </div>
          </div>
        </section>

        <section className="card">
          <div className="card-head">
            <div>
              <h2 className="card-title">Пакеты песен</h2>
              <div className="card-sub">Показываются, когда бесплатные закончились. Купленные песни не сгорают.</div>
            </div>
            <button type="button" className="btn btn-secondary" onClick={() => setEditing({ ...emptyPackage })}>
              <IconPlus width={16} height={16} /> Пакет
            </button>
          </div>
          {!data ? (
            <Empty title="Загружаем…" />
          ) : data.packages.length === 0 ? (
            <Empty title="Пакетов нет">Добавьте хотя бы один, иначе после лимита купить песни будет нельзя.</Empty>
          ) : (
            <div className="row-list">
              {data.packages.map((p) => (
                <div className="row" key={p.id}>
                  <div className="swatch" style={{ background: "var(--accent-soft)", color: "var(--accent-ink)", fontSize: 17, fontWeight: 700 }}>
                    {p.generations}
                  </div>
                  <div className="row-main">
                    <div className="row-title">
                      {p.title} {p.badge && <span className="chip chip-accent">{p.badge}</span>}
                    </div>
                    <div className="row-sub">
                      {p.price_label ?? formatRub(p.price_kopecks / 100)} · {formatRub(p.price_kopecks / 100 / p.generations)} за песню
                      {!p.active && " · скрыт"}
                    </div>
                  </div>
                  <Toggle label={`Продаётся: ${p.title}`} checked={p.active} onChange={() => togglePackage(p)} />
                  <button type="button" className="btn btn-plain" onClick={() => setEditing(p)}>
                    Изменить
                  </button>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>

      <div className="grid grid-2" style={{ marginTop: 16 }}>
        <section className="card">
          <div className="card-head">
            <h2 className="card-title">Последние оплаты</h2>
          </div>
          {purchases.length === 0 ? (
            <Empty title="Оплат пока нет" />
          ) : (
            <div className="table-wrap">
              <table className="data cards">
                <thead>
                  <tr>
                    <th>Когда</th>
                    <th>Пакет</th>
                    <th>Статус</th>
                    <th className="num">Сумма</th>
                  </tr>
                </thead>
                <tbody>
                  {purchases.map((p) => (
                    <tr key={p.id}>
                      <td className="tabular" data-label="Когда">{formatDateTime(p.created_at)}</td>
                      <td data-label="Пакет">{p.title}</td>
                      <td data-label="Статус">
                        {p.status === "succeeded" ? (
                          <span className="chip chip-good">Оплачено</span>
                        ) : p.status === "pending" ? (
                          <span className="chip chip-warn">Ожидает</span>
                        ) : (
                          <span className="chip">Отменено</span>
                        )}
                      </td>
                      <td className="num" data-label="Сумма">{p.amount_label}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
        <GrantCard />
      </div>

      <PackageSheet
        pkg={editing}
        onClose={() => setEditing(null)}
        onSaved={(msg) => {
          toast(msg);
          setEditing(null);
          load();
        }}
      />
    </>
  );
}

function PackageSheet({ pkg, onClose, onSaved }: { pkg: Package | null; onClose: () => void; onSaved: (msg: string) => void }) {
  const [form, setForm] = useState<Package>(emptyPackage);
  const [priceRub, setPriceRub] = useState("25");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!pkg) return;
    setForm(pkg);
    setPriceRub(String(pkg.price_kopecks / 100).replace(".", ","));
    setError(null);
  }, [pkg]);

  const isNew = !pkg?.id;
  const kopecks = Math.round(Number(priceRub.replace(",", ".").replace(/\s/g, "")) * 100);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      const body = { ...form, price_kopecks: kopecks };
      if (isNew) await api.createPackage(body);
      else await api.updatePackage(body);
      onSaved(isNew ? "Пакет добавлен" : "Пакет сохранён");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Не удалось сохранить");
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    if (!pkg?.id || !window.confirm(`Удалить пакет «${pkg.title}»? Если его уже покупали, он просто скроется.`)) return;
    setBusy(true);
    try {
      const r = await api.deletePackage(pkg.id);
      onSaved(r.archived ? "Пакет уже покупали — он скрыт" : "Пакет удалён");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Не удалось удалить");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      title={isNew ? "Новый пакет" : "Пакет песен"}
      open={pkg !== null}
      onClose={onClose}
      footer={
        <>
          {!isNew && (
            <button type="button" className="btn btn-danger" onClick={remove} disabled={busy} style={{ marginRight: "auto" }}>
              Удалить
            </button>
          )}
          <button type="button" className="btn btn-secondary" onClick={onClose}>
            Отмена
          </button>
          <button type="button" className="btn btn-primary" onClick={submit} disabled={busy || !form.title || !(kopecks >= 100)}>
            {isNew ? "Добавить" : "Сохранить"}
          </button>
        </>
      }
    >
      {error && (
        <div className="banner banner-error" role="alert">
          <IconAlert width={18} height={18} /> {error}
        </div>
      )}
      <label className="field">
        <span className="field-label">Название</span>
        <input className="input" value={form.title} maxLength={60} placeholder="3 песни" onChange={(e) => setForm({ ...form, title: e.target.value })} />
      </label>
      <div className="grid" style={{ gridTemplateColumns: "1fr 1fr" }}>
        <label className="field">
          <span className="field-label">Песен в пакете</span>
          <input
            className="input tabular"
            type="number"
            min={1}
            max={1000}
            value={form.generations}
            onChange={(e) => setForm({ ...form, generations: Number(e.target.value) })}
          />
        </label>
        <label className="field">
          <span className="field-label">Цена, ₽</span>
          <input className="input tabular" inputMode="decimal" value={priceRub} onChange={(e) => setPriceRub(e.target.value)} />
        </label>
      </div>
      {form.generations > 0 && kopecks >= 100 && (
        <div className="field-hint">
          {formatRub(kopecks / 100 / form.generations)} за песню
        </div>
      )}
      <label className="field">
        <span className="field-label">Подпись под названием</span>
        <input
          className="input"
          value={form.description}
          maxLength={140}
          placeholder="Когда бесплатные на сегодня закончились"
          onChange={(e) => setForm({ ...form, description: e.target.value })}
        />
      </label>
      <label className="field">
        <span className="field-label">Бейдж</span>
        <input className="input" value={form.badge} maxLength={24} placeholder="Выгодно" onChange={(e) => setForm({ ...form, badge: e.target.value })} />
        <span className="field-hint">Необязательно. Выделяет пакет на экране оплаты.</span>
      </label>
      <label className="field">
        <span className="field-label">Порядок</span>
        <input className="input tabular" type="number" value={form.sort} onChange={(e) => setForm({ ...form, sort: Number(e.target.value) })} />
        <span className="field-hint">Меньше — выше в списке</span>
      </label>
      <div className="row">
        <div className="row-main">
          <div className="row-title">Продаётся</div>
          <div className="row-sub">Скрытый пакет не видно в приложении</div>
        </div>
        <Toggle label="Продаётся" checked={form.active} onChange={(v) => setForm({ ...form, active: v })} />
      </div>
    </Sheet>
  );
}

function GrantCard() {
  const toast = useToast();
  const [userId, setUserId] = useState("");
  const [credits, setCredits] = useState(3);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const r = await api.grant(userId.trim(), credits, reason);
      toast(`Начислено. На балансе ${r.paid_credits} ${plural(r.paid_credits, "песня", "песни", "песен")}`);
      setUserId("");
      setReason("");
    } catch (err) {
      toast(err instanceof ApiError ? err.message : "Не удалось начислить");
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="card">
      <div className="card-head">
        <div>
          <h2 className="card-title">Начислить песни</h2>
          <div className="card-sub">Компенсация или подарок: песни добавятся к купленным</div>
        </div>
      </div>
      <form className="stack" onSubmit={submit}>
        <label className="field">
          <span className="field-label">ID пользователя</span>
          <input className="input tabular" value={userId} onChange={(e) => setUserId(e.target.value)} placeholder="019290a0-…" required />
          <span className="field-hint">ID можно скопировать в разделе «Генерации» — колонка «Пользователь»</span>
        </label>
        <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 12 }}>
          <span className="field-label">Сколько песен</span>
          <Stepper label="Сколько песен" value={credits} min={1} max={100} onChange={setCredits} />
        </div>
        <label className="field">
          <span className="field-label">Причина</span>
          <input className="input" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="Сбой генерации 16 сентября" />
        </label>
        <div>
          <button type="submit" className="btn btn-primary" disabled={busy || !userId.trim()}>
            Начислить {credits} {plural(credits, "песню", "песни", "песен")}
          </button>
        </div>
      </form>
    </section>
  );
}
