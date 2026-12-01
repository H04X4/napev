import { useEffect, useState } from "react";
import { api, ApiError } from "../api/client";
import type { Catalog as CatalogData, CatalogItem, CatalogKind } from "../api/types";
import { Empty, Segmented, Sheet, Toggle, useToast } from "../components/Controls";
import { IconAlert, IconPlus } from "../components/Icons";
import { PageHead } from "../layout/Shell";

const KINDS: { value: CatalogKind; label: string; key: keyof CatalogData; hint: string }[] = [
  { value: "occasion", label: "Поводы", key: "occasions", hint: "Первый шаг создания песни и карточки на главном экране" },
  { value: "genre", label: "Жанры", key: "genres", hint: "Подсказка уходит в модель музыки как описание аранжировки" },
  { value: "voice", label: "Голоса", key: "voices", hint: "Кто исполняет песню" },
  { value: "mood", label: "Настроение", key: "moods", hint: "Влияет на текст и темп" },
];

const blank = (kind: CatalogKind, sort: number): CatalogItem => ({
  id: "",
  kind,
  slug: "",
  title: "",
  subtitle: "",
  emoji: "",
  prompt_hint: "",
  color_from: "#FF5F6D",
  color_to: "#FFC371",
  sort,
  active: true,
});

export function Catalog() {
  const toast = useToast();
  const [kind, setKind] = useState<CatalogKind>("occasion");
  const [data, setData] = useState<CatalogData | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<CatalogItem | null>(null);

  const load = () =>
    api
      .catalog()
      .then(setData)
      .catch((e) => setError(e instanceof ApiError ? e.message : "Не удалось загрузить"));

  useEffect(() => {
    load();
  }, []);

  const meta = KINDS.find((k) => k.value === kind)!;
  const items = data?.[meta.key] ?? [];

  const toggle = async (item: CatalogItem) => {
    try {
      await api.updateCatalogItem({ ...item, active: !item.active });
      toast(item.active ? `«${item.title}» скрыт в приложении` : `«${item.title}» снова виден`);
      load();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось сохранить");
    }
  };

  return (
    <>
      <PageHead title="Каталог" subtitle="Что человек выбирает, когда создаёт песню">
        <Segmented label="Раздел" value={kind} options={KINDS.map(({ value, label }) => ({ value, label }))} onChange={setKind} />
      </PageHead>

      {error && (
        <div className="banner banner-error" role="alert" style={{ marginBottom: 16 }}>
          <IconAlert width={18} height={18} /> {error}
        </div>
      )}

      <section className="card">
        <div className="card-head">
          <div>
            <h2 className="card-title">{meta.label}</h2>
            <div className="card-sub">{meta.hint}</div>
          </div>
          <button
            type="button"
            className="btn btn-secondary"
            onClick={() => setEditing(blank(kind, (items[items.length - 1]?.sort ?? 0) + 10))}
          >
            <IconPlus width={16} height={16} /> Добавить
          </button>
        </div>
        {!data ? (
          <Empty title="Загружаем…" />
        ) : items.length === 0 ? (
          <Empty title="Пусто">Добавьте первый вариант.</Empty>
        ) : (
          <div className="row-list">
            {items.map((item) => (
              <div className="row" key={item.id} style={{ opacity: item.active ? 1 : 0.6 }}>
                <div className="swatch" style={{ background: `linear-gradient(135deg, ${item.color_from}, ${item.color_to})` }} aria-hidden="true">
                  {item.emoji}
                </div>
                <div className="row-main">
                  <div className="row-title">
                    {item.title} <span className="muted tabular" style={{ fontWeight: 400, fontSize: 13 }}>{item.slug}</span>
                  </div>
                  <div className="row-sub">{item.subtitle || item.prompt_hint || "—"}</div>
                </div>
                <Toggle label={`Показывать: ${item.title}`} checked={item.active} onChange={() => toggle(item)} />
                <button type="button" className="btn btn-plain" onClick={() => setEditing(item)}>
                  Изменить
                </button>
              </div>
            ))}
          </div>
        )}
      </section>

      <ItemSheet
        item={editing}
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

function ItemSheet({ item, onClose, onSaved }: { item: CatalogItem | null; onClose: () => void; onSaved: (msg: string) => void }) {
  const [form, setForm] = useState<CatalogItem | null>(item);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setForm(item);
    setError(null);
  }, [item]);

  if (!form) return null;
  const isNew = !form.id;
  const set = (patch: Partial<CatalogItem>) => setForm({ ...form, ...patch });

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      if (isNew) await api.createCatalogItem(form);
      else await api.updateCatalogItem(form);
      onSaved(isNew ? "Добавлено" : "Сохранено");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Не удалось сохранить");
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    if (!window.confirm(`Удалить «${form.title}»? Уже созданные песни не пострадают. Чтобы просто спрятать вариант, выключите его.`)) return;
    setBusy(true);
    try {
      await api.deleteCatalogItem(form.id);
      onSaved("Удалено");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Не удалось удалить");
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet
      title={isNew ? "Новый вариант" : form.title || "Вариант"}
      open={item !== null}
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
          <button type="button" className="btn btn-primary" onClick={submit} disabled={busy || !form.title || !form.slug}>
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

      <div className="card" style={{ padding: 0, overflow: "hidden", boxShadow: "none" }}>
        <div
          style={{
            height: 120,
            borderRadius: 18,
            background: `linear-gradient(135deg, ${form.color_from}, ${form.color_to})`,
            display: "flex",
            alignItems: "flex-end",
            justifyContent: "space-between",
            padding: 16,
            color: "#fff",
          }}
        >
          <div style={{ textShadow: "0 1px 8px rgba(0,0,0,.25)" }}>
            <div style={{ fontWeight: 700, fontSize: 20 }}>{form.title || "Название"}</div>
            <div style={{ fontSize: 13, opacity: 0.9 }}>{form.subtitle}</div>
          </div>
          <div style={{ fontSize: 40 }} aria-hidden="true">
            {form.emoji}
          </div>
        </div>
      </div>

      <div className="grid" style={{ gridTemplateColumns: "1fr 88px" }}>
        <label className="field">
          <span className="field-label">Название</span>
          <input className="input" value={form.title} maxLength={40} onChange={(e) => set({ title: e.target.value })} />
        </label>
        <label className="field">
          <span className="field-label">Эмодзи</span>
          <input className="input" value={form.emoji} maxLength={8} onChange={(e) => set({ emoji: e.target.value })} style={{ textAlign: "center" }} />
        </label>
      </div>
      <label className="field">
        <span className="field-label">Подзаголовок</span>
        <input className="input" value={form.subtitle} maxLength={60} onChange={(e) => set({ subtitle: e.target.value })} />
      </label>
      <label className="field">
        <span className="field-label">Код</span>
        <input
          className="input tabular"
          value={form.slug}
          maxLength={40}
          placeholder="teachers_day"
          onChange={(e) => set({ slug: e.target.value.toLowerCase().replace(/[^a-z0-9_]/g, "_") })}
        />
        <span className="field-hint">Латиница и _. Хранится в песнях и аналитике — после запуска лучше не менять.</span>
      </label>
      <label className="field">
        <span className="field-label">Подсказка для генерации</span>
        <textarea className="input" value={form.prompt_hint} maxLength={300} onChange={(e) => set({ prompt_hint: e.target.value })} />
        <span className="field-hint">Уходит в модель: стиль, инструменты, темп, настроение</span>
      </label>
      <div className="grid" style={{ gridTemplateColumns: "1fr 1fr 1fr" }}>
        <label className="field">
          <span className="field-label">Цвет 1</span>
          <input className="input" type="color" value={form.color_from} onChange={(e) => set({ color_from: e.target.value.toUpperCase() })} />
        </label>
        <label className="field">
          <span className="field-label">Цвет 2</span>
          <input className="input" type="color" value={form.color_to} onChange={(e) => set({ color_to: e.target.value.toUpperCase() })} />
        </label>
        <label className="field">
          <span className="field-label">Порядок</span>
          <input className="input tabular" type="number" value={form.sort} onChange={(e) => set({ sort: Number(e.target.value) })} />
        </label>
      </div>
      <div className="row">
        <div className="row-main">
          <div className="row-title">Показывать в приложении</div>
        </div>
        <Toggle label="Показывать в приложении" checked={form.active} onChange={(v) => set({ active: v })} />
      </div>
    </Sheet>
  );
}
