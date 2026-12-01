import { useCallback, useEffect, useMemo, useState, type ReactNode } from "react";
import { api, ApiError } from "../../api/client";
import type {
  Package,
  PaymentEvent,
  ProviderStatus,
  Purchase,
  TestPurchase,
  YooMoneyKeyName,
  YooMoneyKeysInput,
  YooMoneyStatus,
} from "../../api/types";
import { Empty, useToast } from "../../components/Controls";
import {
  IconAlert,
  IconBell,
  IconCheck,
  IconClock,
  IconExternal,
  IconMinus,
  IconRefresh,
  IconSearch,
  IconWallet,
} from "../../components/Icons";
import { formatAgo, formatDateTime, formatKopecks, plural } from "../../lib/format";
import { CopyField, Facts, readStored, StatusBadge, useOnReturn, usePolling, WaitBadge, writeStored } from "./shared";

const errorText = (e: unknown, fallback: string) => (e instanceof ApiError ? e.message : fallback);

/**
 * The payment check: is money accepted (wallet), confirmed (notifications, history)
 * and credited (a real test payment), plus the journal of everything that happened.
 */
export function Payments() {
  const [status, setStatus] = useState<ProviderStatus | null>(null);
  const [statusError, setStatusError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [events, setEvents] = useState<PaymentEvent[] | null>(null);
  const [purchases, setPurchases] = useState<Purchase[] | null>(null);

  const loadStatus = useCallback(() => {
    setLoading(true);
    return api
      .paymentProvider()
      .then((s) => {
        setStatus(s);
        setStatusError(null);
      })
      .catch((e) => setStatusError(errorText(e, "Не удалось получить статус оплаты")))
      .finally(() => setLoading(false));
  }, []);

  const loadLists = useCallback(() => {
    api.paymentEvents(30).then((r) => setEvents(r.items)).catch(() => {});
    api.purchases(15).then((r) => setPurchases(r.items)).catch(() => {});
  }, []);

  const reload = useCallback(() => {
    loadStatus();
    loadLists();
  }, [loadStatus, loadLists]);

  useEffect(reload, [reload]);
  // Coming back from YooMoney (wallet connected, test notification sent) shows the result at once.
  useOnReturn(reload);
  usePolling(loadLists, 15000);

  const ym = status?.yoomoney;

  return (
    <div className="stack">
      {statusError && (
        <div className="banner banner-error" role="alert">
          <IconAlert width={18} height={18} />
          <div>{statusError}</div>
        </div>
      )}

      <Summary status={status} loading={loading} onRefresh={reload} />

      <div className="check-grid">
        {ym ? <YooMoneySetup ym={ym} onChanged={reload} /> : <ProviderNote status={status} />}
        <TestPayment ready={status?.ready ?? false} onChanged={loadLists} />
      </div>

      <div className="check-grid">
        <Journal events={events} onRefresh={loadLists} />
        <RecentPurchases purchases={purchases} onChanged={reload} />
      </div>
    </div>
  );
}

/* ---------- Summary ---------- */

function Summary({ status, loading, onRefresh }: { status: ProviderStatus | null; loading: boolean; onRefresh: () => void }) {
  const ym = status?.yoomoney;
  const historyOk = !!ym && ym.history_access && !ym.account_error && !ym.last_auto_check_error;

  return (
    <section className={`card ${loading && !status ? "loading" : ""}`} aria-live="polite">
      <div className="status-hero">
        <span className={`status-icon ${status?.ready ? "status-icon-good" : "status-icon-warn"}`} aria-hidden="true">
          {status?.ready ? <IconCheck /> : <IconAlert />}
        </span>
        <div className="status-text">
          <div className="status-kicker">{providerTitle(status?.provider)}</div>
          <h2 className="status-title">{!status ? "Проверяем…" : status.ready ? "Оплата принимается" : "Оплата не готова"}</h2>
        </div>
        <button type="button" className="icon-btn" onClick={onRefresh} disabled={loading} aria-label="Обновить статус">
          <IconRefresh width={20} height={20} />
        </button>
      </div>
      {status && <p className="status-message">{status.message}</p>}

      {ym && (
        <div className="status-tiles">
          <Tile
            icon={<IconWallet />}
            state={ym.wallet ? "good" : "bad"}
            title="Приём"
            value={ym.wallet ? `Кошелёк ${maskWallet(ym.wallet)}` : "Кошелёк не подключён"}
          />
          <Tile
            icon={<IconBell />}
            state={!ym.notification_secret_set ? "bad" : badSignatureIsLatest(ym) ? "bad" : ym.last_notification_at || ym.last_test_notification_at ? "good" : "warn"}
            title="Мгновенное подтверждение"
            value={
              !ym.notification_secret_set
                ? "Секрет уведомлений не задан"
                : badSignatureIsLatest(ym)
                  ? "Подпись не сходится"
                  : ym.last_notification_at || ym.last_test_notification_at
                    ? `Уведомление ${formatAgo(latest(ym.last_notification_at, ym.last_test_notification_at)!)}`
                    : "Уведомлений ещё не было"
            }
          />
          <Tile
            icon={<IconSearch />}
            state={historyOk ? "good" : ym.history_access ? "bad" : "warn"}
            title="Автопроверка"
            value={
              !ym.history_access
                ? "Нет доступа к истории"
                : ym.account_error || ym.last_auto_check_error || `Раз в ${ym.auto_check_every_sec} с`
            }
          />
        </div>
      )}
    </section>
  );
}

function Tile({ icon, state, title, value }: { icon: ReactNode; state: "good" | "warn" | "bad"; title: string; value: string }) {
  return (
    <div className={`status-tile status-tile-${state}`}>
      <span className="status-tile-icon" aria-hidden="true">
        {icon}
      </span>
      <div className="status-tile-text">
        <div className="status-tile-title">{title}</div>
        <div className="status-tile-value">{value}</div>
      </div>
      <span className="visually-hidden">{state === "good" ? "работает" : state === "warn" ? "требует внимания" : "не работает"}</span>
    </div>
  );
}

function ProviderNote({ status }: { status: ProviderStatus | null }) {
  if (!status) return <section className="card loading" style={{ minHeight: 160 }} />;
  return (
    <section className="card">
      <h2 className="card-title">Провайдер: {providerTitle(status.provider)}</h2>
      <p className="card-sub" style={{ marginTop: 6 }}>
        {status.message}
      </p>
    </section>
  );
}

/* ---------- YooMoney setup ---------- */

function YooMoneySetup({ ym, onChanged }: { ym: YooMoneyStatus; onChanged: () => void }) {
  const historyOk = ym.history_access && !ym.account_error;
  const notificationsSeen = !!(ym.last_notification_at || ym.last_test_notification_at);

  return (
    <section className="card">
      <div className="card-head">
        <div>
          <h2 className="card-title">Настройка ЮMoney</h2>
          <div className="card-sub">Все ключи вставляются здесь и хранятся на сервере в зашифрованном виде</div>
        </div>
      </div>
      <ol className="steps">
        <Step n={1} state={ym.app_configured ? "done" : "todo"} title="Приложение ЮMoney" badge={ym.app_configured ? <StatusBadge ok okText="Ключи есть" /> : null}>
          <AppStep ym={ym} onChanged={onChanged} />
        </Step>
        <Step
          n={2}
          state={ym.wallet && historyOk ? "done" : ym.wallet ? "warn" : "todo"}
          title="Кошелёк и доступ к истории"
          badge={ym.wallet ? <StatusBadge ok={historyOk} okText="Подключён" badText="Без истории" /> : null}
        >
          <WalletStep ym={ym} historyOk={historyOk} onChanged={onChanged} />
        </Step>
        <Step
          n={3}
          state={!ym.notification_secret_set || badSignatureIsLatest(ym) ? "todo" : notificationsSeen ? "done" : "warn"}
          title="HTTP-уведомления"
          badge={
            !ym.notification_secret_set ? null : badSignatureIsLatest(ym) ? (
              <StatusBadge ok={false} badText="Неверная подпись" />
            ) : notificationsSeen ? (
              <StatusBadge ok okText="Приходят" />
            ) : (
              <WaitBadge>Ждём тест</WaitBadge>
            )
          }
        >
          <NotificationsStep ym={ym} onChanged={onChanged} />
        </Step>
        <Step
          n={4}
          state={historyOk && !ym.last_auto_check_error ? "done" : ym.history_access ? "warn" : "todo"}
          title="Автопроверка истории"
          badge={historyOk && !ym.last_auto_check_error ? <StatusBadge ok okText="Работает" /> : null}
        >
          <AutoCheckStep ym={ym} historyOk={historyOk} onChanged={onChanged} />
        </Step>
      </ol>
    </section>
  );
}

function Step({
  n,
  state,
  title,
  badge,
  children,
}: {
  n: number;
  state: "done" | "warn" | "todo";
  title: string;
  badge?: ReactNode;
  children: ReactNode;
}) {
  return (
    <li className={`step step-${state}`}>
      <span className="step-mark" aria-hidden="true">
        {state === "done" ? <IconCheck /> : state === "warn" ? <IconMinus /> : n}
      </span>
      <div className="step-content">
        <div className="step-head">
          <h3 className="step-title">{title}</h3>
          {badge}
        </div>
        <div className="step-body">{children}</div>
      </div>
    </li>
  );
}

/* ---------- Key fields ---------- */

type FieldSpec = {
  name: YooMoneyKeyName;
  label: string;
  secret?: boolean;
  placeholder: string;
  hint?: ReactNode;
  numeric?: boolean;
};

/**
 * Edits a few YooMoney keys and saves only what changed. Public values (wallet, client_id)
 * are shown as they are; secrets never come back from the server, only whether one is
 * stored and its last characters.
 */
function KeysEditor({
  ym,
  fields,
  submitLabel,
  savedMessage,
  onChanged,
}: {
  ym: YooMoneyStatus;
  fields: FieldSpec[];
  submitLabel: string;
  savedMessage: string;
  onChanged: () => void;
}) {
  const toast = useToast();
  const initial = () => Object.fromEntries(fields.map((f) => [f.name, f.secret ? "" : ym.keys[f.name].value ?? ""])) as Record<YooMoneyKeyName, string>;
  const [draft, setDraft] = useState(initial);
  const [shown, setShown] = useState<Partial<Record<YooMoneyKeyName, boolean>>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // Start over from the stored values whenever they change (after a save or a reload).
  const stored = JSON.stringify(fields.map((f) => ym.keys[f.name]));
  const [seen, setSeen] = useState(stored);
  if (seen !== stored) {
    setSeen(stored);
    setDraft(initial());
  }

  const changed = fields.filter((f) => (f.secret ? draft[f.name].trim() !== "" : draft[f.name].trim() !== (ym.keys[f.name].value ?? "")));

  const send = async (body: YooMoneyKeysInput, message: string) => {
    setBusy(true);
    setError(null);
    try {
      await api.saveYooMoneyKeys(body);
      setShown({});
      toast(message);
      onChanged();
    } catch (e) {
      setError(errorText(e, "Не удалось сохранить"));
    } finally {
      setBusy(false);
    }
  };

  const submit = () => {
    if (changed.length === 0) return;
    send(Object.fromEntries(changed.map((f) => [f.name, draft[f.name].trim()])), savedMessage);
  };

  const remove = (f: FieldSpec) => {
    if (!window.confirm(`Удалить ${f.label.toLowerCase()} из админки?`)) return;
    send({ [f.name]: "" }, `${f.label}: удалено`);
  };

  return (
    <form
      className="keys-form"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
    >
      {fields.map((f) => {
        const state = ym.keys[f.name];
        const id = `ym-${f.name}`;
        return (
          <div className="field key-field" key={f.name}>
            <div className="key-label-row">
              <label className="field-label" htmlFor={id}>
                {f.label}
              </label>
              {state.source === "server" && <span className="chip key-source">с сервера</span>}
            </div>
            {f.secret && state.set && (
              <div className="secret-state">
                <IconCheck width={16} height={16} />
                <span>
                  Сохранён{state.hint ? <span className="tabular"> · …{state.hint}</span> : null}. Чтобы заменить — вставьте новый.
                </span>
                {state.source === "panel" && (
                  <button type="button" className="btn btn-danger btn-inline" onClick={() => remove(f)} disabled={busy}>
                    Удалить
                  </button>
                )}
              </div>
            )}
            <div className={f.secret ? "input-with-action" : undefined}>
              <input
                id={id}
                className="input tabular"
                type={f.secret && !shown[f.name] ? "password" : "text"}
                inputMode={f.numeric ? "numeric" : undefined}
                value={draft[f.name]}
                onChange={(e) => setDraft({ ...draft, [f.name]: e.target.value })}
                placeholder={f.secret && state.set ? "Новое значение" : f.placeholder}
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
              />
              {f.secret && (
                <button type="button" className="btn btn-plain input-action" onClick={() => setShown({ ...shown, [f.name]: !shown[f.name] })} aria-pressed={!!shown[f.name]}>
                  {shown[f.name] ? "Скрыть" : "Показать"}
                </button>
              )}
            </div>
            {f.hint && <div className="field-hint">{f.hint}</div>}
          </div>
        );
      })}

      {error && (
        <div className="banner banner-error" role="alert">
          <IconAlert width={18} height={18} />
          <div>{error}</div>
        </div>
      )}

      <div className="step-actions">
        <button type="submit" className="btn btn-primary" disabled={busy || changed.length === 0}>
          {busy ? "Сохраняем…" : submitLabel}
        </button>
        {changed.length > 0 && !busy && (
          <button type="button" className="btn btn-plain" onClick={() => setDraft(initial())}>
            Отменить
          </button>
        )}
      </div>
    </form>
  );
}

function AppStep({ ym, onChanged }: { ym: YooMoneyStatus; onChanged: () => void }) {
  return (
    <>
      <p className="step-text">
        Нужны для кнопки «Подключить через ЮMoney». Создайте приложение на{" "}
        <a href="https://yoomoney.ru/myservices/new" target="_blank" rel="noopener noreferrer" className="link">
          yoomoney.ru/myservices
          <IconExternal width={14} height={14} />
        </a>
        , отметьте проверку подлинности (client_secret) и укажите адрес возврата:
      </p>
      <CopyField value={ym.redirect_uri} label="Redirect URI" />
      <KeysEditor
        ym={ym}
        onChanged={onChanged}
        submitLabel="Сохранить ключи приложения"
        savedMessage="Ключи приложения сохранены"
        fields={[
          { name: "client_id", label: "client_id", placeholder: "Идентификатор приложения, 64 символа" },
          { name: "client_secret", label: "client_secret", secret: true, placeholder: "Секретное слово приложения" },
        ]}
      />
    </>
  );
}

const ACCOUNT_STATUS: Record<string, string> = {
  anonymous: "анонимный",
  named: "именной",
  identified: "идентифицированный",
};

function WalletStep({ ym, historyOk, onChanged }: { ym: YooMoneyStatus; historyOk: boolean; onChanged: () => void }) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);

  const connect = async () => {
    // Open the window during the click so the browser doesn't block it, then post the
    // OAuth form into it (YooMoney recommends POST for the authorization request).
    const target = "napev-yoomoney";
    const win = window.open("about:blank", target);
    setBusy(true);
    try {
      const req = await api.connectYooMoney();
      const form = document.createElement("form");
      form.method = "post";
      form.action = req.action;
      form.target = win ? target : "_self";
      for (const [name, value] of Object.entries(req.fields)) {
        const input = document.createElement("input");
        input.type = "hidden";
        input.name = name;
        input.value = value;
        form.appendChild(input);
      }
      document.body.appendChild(form);
      form.submit();
      form.remove();
      toast("Разрешите доступ в ЮMoney и вернитесь сюда");
    } catch (e) {
      win?.close();
      toast(errorText(e, "Не удалось начать подключение"));
    } finally {
      setBusy(false);
    }
  };

  const revoke = async () => {
    if (!window.confirm("Отозвать доступ к истории? Оплаты продолжат приходить, но подтверждать их будут только уведомления.")) return;
    setBusy(true);
    try {
      await api.disconnectYooMoney();
      toast("Доступ к истории отозван");
      onChanged();
    } catch (e) {
      toast(errorText(e, "Не удалось отозвать доступ"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <p className="step-text">
        На этот кошелёк приходят оплаты. Доступ к истории нужен только для чтения: номер кошелька и входящие переводы — списывать деньги приложение не может.
      </p>

      {ym.wallet && (
        <Facts
          items={[
            ["Номер", <span className="tabular">{ym.wallet}</span>],
            ...(ym.account
              ? ([
                  ["Статус", ACCOUNT_STATUS[ym.account.status] ?? ym.account.status],
                  ["Баланс", <span className="tabular">{formatKopecks(ym.account.balance_kopecks)}</span>],
                ] as [string, ReactNode][])
              : []),
            [
              "Доступ к истории",
              ym.account_error ? <span className="text-bad">{ym.account_error}</span> : ym.history_access ? "есть, только чтение" : <span className="text-warn">нет</span>,
            ],
          ]}
        />
      )}

      {ym.account?.status === "anonymous" && (
        <div className="banner">
          <IconAlert width={18} height={18} />
          <div>Анонимный кошелёк: у ЮMoney низкие лимиты на приём переводов. Для продаж лучше именной или идентифицированный.</div>
        </div>
      )}

      <div className="step-actions">
        <button
          type="button"
          className={`btn ${historyOk ? "btn-secondary" : "btn-primary"}`}
          onClick={connect}
          disabled={busy || !ym.app_configured}
          title={ym.app_configured ? undefined : "Сначала сохраните client_id и client_secret в шаге 1"}
        >
          <IconWallet width={16} height={16} />
          {historyOk ? "Переподключить через ЮMoney" : "Подключить через ЮMoney"}
        </button>
        {ym.keys.access_token.source === "panel" && (
          <button type="button" className="btn btn-danger" onClick={revoke} disabled={busy}>
            Отозвать доступ
          </button>
        )}
      </div>
      {!ym.app_configured && <div className="field-hint">Кнопка заработает после шага 1. Или вставьте номер кошелька и готовый токен ниже.</div>}

      <details className="disclosure" open={!ym.wallet && !ym.app_configured}>
        <summary>Вставить номер кошелька и токен вручную</summary>
        <KeysEditor
          ym={ym}
          onChanged={onChanged}
          submitLabel="Сохранить"
          savedMessage="Кошелёк сохранён"
          fields={[
            {
              name: "wallet",
              label: "Номер кошелька",
              placeholder: "4100 1234 5678 9012",
              numeric: true,
              hint: "ЮMoney → профиль → номер кошелька. Если вставите токен, номер заполнится сам.",
            },
            {
              name: "access_token",
              label: "Токен доступа",
              secret: true,
              placeholder: "410012345678901.ABCDEF…",
              hint: "Необязательно. Токен с правами account-info и operation-history — проверим его в ЮMoney при сохранении.",
            },
          ]}
        />
      </details>
    </>
  );
}

function NotificationsStep({ ym, onChanged }: { ym: YooMoneyStatus; onChanged: () => void }) {
  const badLatest = badSignatureIsLatest(ym);
  return (
    <>
      <p className="step-text">Подтверждают оплату за секунды. Настраиваются один раз в кошельке:</p>
      <ol className="howto">
        <li>
          Откройте{" "}
          <a href={ym.notification_settings_url} target="_blank" rel="noopener noreferrer" className="link">
            настройки HTTP-уведомлений
            <IconExternal width={14} height={14} />
          </a>
        </li>
        <li>
          Вставьте адрес и отметьте «Отправлять HTTP-уведомления»:
          <CopyField value={ym.notification_url} label="Адрес для уведомлений" />
        </li>
        <li>
          Скопируйте секрет со страницы ЮMoney и сохраните здесь:
          <KeysEditor
            ym={ym}
            onChanged={onChanged}
            submitLabel="Сохранить секрет"
            savedMessage="Секрет сохранён — нажмите «Протестировать» в ЮMoney"
            fields={[{ name: "notification_secret", label: "Секрет уведомлений", secret: true, placeholder: "Секрет со страницы HTTP-уведомлений" }]}
          />
        </li>
        <li>Нажмите в ЮMoney «Протестировать» — отметка появится ниже.</li>
      </ol>

      {badLatest && (
        <div className="banner banner-error" role="alert">
          <IconAlert width={18} height={18} />
          <div>
            {capitalize(formatAgo(ym.last_bad_signature_at!))} пришло уведомление с неверной подписью. Секрет здесь не совпадает с секретом в ЮMoney — скопируйте его заново.
          </div>
        </div>
      )}

      <div className="signals">
        <Signal ok={!!ym.last_test_notification_at} label="Тестовое уведомление" value={ym.last_test_notification_at ? formatAgo(ym.last_test_notification_at) : "ещё не приходило"} />
        <Signal ok={!!ym.last_notification_at} label="Уведомление об оплате" value={ym.last_notification_at ? formatAgo(ym.last_notification_at) : "ещё не было"} />
      </div>
    </>
  );
}

const capitalize = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

function Signal({ ok, label, value }: { ok: boolean; label: string; value: string }) {
  return (
    <div className="signal">
      <span className={`signal-dot ${ok ? "signal-dot-good" : ""}`} aria-hidden="true" />
      <span className="signal-label">{label}</span>
      <span className="signal-value">{value}</span>
    </div>
  );
}

function AutoCheckStep({ ym, historyOk, onChanged }: { ym: YooMoneyStatus; historyOk: boolean; onChanged: () => void }) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);

  const sync = async () => {
    setBusy(true);
    try {
      const res = await api.syncYooMoney();
      toast(res.credited ? `Найдено оплат: ${res.credited} — песни зачислены` : res.message);
    } catch (e) {
      toast(errorText(e, "Проверка не удалась"));
    } finally {
      setBusy(false);
      onChanged();
    }
  };

  return (
    <>
      <p className="step-text">
        Раз в {ym.auto_check_every_sec} с ищем в истории операций оплаты, по которым не пришло уведомление, и зачисляем их. Неоплаченные страницы оплаты закрываются через сутки.
      </p>
      {ym.history_access ? (
        <Facts
          items={[
            [
              "Последняя проверка",
              ym.last_auto_check_error ? (
                <span className="text-bad">{ym.last_auto_check_error}</span>
              ) : ym.last_auto_check_at ? (
                formatAgo(ym.last_auto_check_at)
              ) : (
                "ещё не было"
              ),
            ],
            ["Ждут оплаты", `${ym.pending_purchases} ${plural(ym.pending_purchases, "покупка", "покупки", "покупок")} за сутки`],
          ]}
        />
      ) : (
        <p className="step-text text-warn">Нужен доступ к истории — подключите кошелёк или вставьте токен в шаге 2.</p>
      )}
      <div className="step-actions">
        <button type="button" className="btn btn-secondary" onClick={sync} disabled={busy || !historyOk}>
          <IconRefresh width={16} height={16} />
          {busy ? "Проверяем…" : "Проверить сейчас"}
        </button>
      </div>
    </>
  );
}

/* ---------- Test payment ---------- */

const TEST_KEY = "napev.admin.check.purchase";

function TestPayment({ ready, onChanged }: { ready: boolean; onChanged: () => void }) {
  const toast = useToast();
  const [packages, setPackages] = useState<Package[]>([]);
  const [packageId, setPackageId] = useState("");
  const [amount, setAmount] = useState("");
  const [purchase, setPurchase] = useState<TestPurchase | null>(null);
  const [busy, setBusy] = useState(false);
  const [checking, setChecking] = useState(false);
  const [checkNote, setCheckNote] = useState<string | null>(null);

  useEffect(() => {
    api
      .pricing()
      .then((p) => {
        const active = p.packages.filter((x) => x.active);
        setPackages(active);
        setPackageId((cur) => cur || active[0]?.id || "");
      })
      .catch(() => {});
    // Keep following a payment started before a reload.
    const saved = readStored(TEST_KEY);
    if (saved) {
      api
        .testPurchase(saved)
        .then(setPurchase)
        .catch(() => writeStored(TEST_KEY, null));
    }
  }, []);

  const pkg = packages.find((p) => p.id === packageId);
  const amountKopecks = amount.trim() ? Math.round(parseFloat(amount.replace(",", ".")) * 100) : 0;
  const amountInvalid = amount.trim() !== "" && (!Number.isFinite(amountKopecks) || amountKopecks < 200 || amountKopecks > 100000);
  const charge = amountKopecks > 0 && !amountInvalid ? amountKopecks : pkg?.price_kopecks ?? 0;

  const refresh = useCallback(() => {
    if (!purchase) return;
    api
      .testPurchase(purchase.id)
      .then((p) => {
        setPurchase(p);
        if (p.status === "succeeded") onChanged();
      })
      .catch(() => {});
  }, [purchase, onChanged]);

  usePolling(refresh, 4000, purchase?.status === "pending");
  useOnReturn(refresh);

  const pay = async () => {
    // Open the tab during the click so the browser doesn't block it.
    const tab = window.open("about:blank", "_blank");
    setBusy(true);
    setCheckNote(null);
    try {
      const p = await api.createTestPurchase(packageId || undefined, amountKopecks > 0 ? amountKopecks : undefined);
      setPurchase(p);
      writeStored(TEST_KEY, p.id);
      if (p.confirmation_url) {
        if (tab) tab.location.href = p.confirmation_url;
        else window.location.href = p.confirmation_url;
      } else {
        tab?.close();
      }
      onChanged();
    } catch (e) {
      tab?.close();
      toast(errorText(e, "Не удалось создать платёж"));
    } finally {
      setBusy(false);
    }
  };

  const check = async () => {
    if (!purchase) return;
    setChecking(true);
    try {
      const res = await api.checkPurchase(purchase.id);
      setPurchase((cur) => ({ ...(cur as TestPurchase), ...res.purchase, paid_credits: res.paid_credits, confirmation_url: cur?.confirmation_url }));
      setCheckNote(res.message);
      onChanged();
    } catch (e) {
      setCheckNote(errorText(e, "Проверка не удалась"));
    } finally {
      setChecking(false);
    }
  };

  const reset = () => {
    setPurchase(null);
    setCheckNote(null);
    writeStored(TEST_KEY, null);
  };

  return (
    <section className="card">
      <div className="card-head">
        <div>
          <h2 className="card-title">Тестовая оплата</h2>
          <div className="card-sub">Настоящие деньги картой или кошельком. Песни придут на ваш админ-аккаунт, в выручку покупка не попадёт.</div>
        </div>
      </div>

      {!purchase ? (
        <div className="stack">
          <div className="form-grid">
            <label className="field">
              <span className="field-label">Пакет</span>
              <select className="input" value={packageId} onChange={(e) => setPackageId(e.target.value)} disabled={packages.length === 0}>
                {packages.length === 0 && <option>Нет активных пакетов</option>}
                {packages.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.title} — {p.price_label}
                  </option>
                ))}
              </select>
            </label>
            <label className="field">
              <span className="field-label">Сумма, ₽</span>
              <input
                className="input tabular"
                inputMode="decimal"
                value={amount}
                onChange={(e) => setAmount(e.target.value.replace(/[^\d.,]/g, ""))}
                placeholder={pkg ? String(pkg.price_kopecks / 100) : ""}
                aria-invalid={amountInvalid}
                aria-describedby="test-amount-hint"
              />
            </label>
          </div>
          <div id="test-amount-hint" className={`field-hint ${amountInvalid ? "text-bad" : ""}`}>
            {amountInvalid
              ? "Сумма — от 2 до 1000 ₽"
              : "Можно заплатить меньше цены пакета, от 2 ₽. Комиссия ЮMoney (до 3%) удерживается из суммы, которая придёт на кошелёк."}
          </div>
          <button type="button" className="btn btn-primary btn-large" onClick={pay} disabled={busy || !ready || !pkg || amountInvalid}>
            {busy ? "Создаём платёж…" : `Оплатить ${charge ? formatKopecks(charge) : ""}`}
          </button>
          {!ready && <div className="field-hint">Сначала завершите настройку приёма оплаты.</div>}
        </div>
      ) : (
        <div className="stack">
          <div className="test-head">
            <div className="row-main">
              <div className="row-title">
                {purchase.title} · <span className="tabular">{purchase.amount_label}</span>
              </div>
              <div className="row-sub">Создан {formatDateTime(purchase.created_at)}</div>
            </div>
            <PurchaseStatus p={purchase} />
          </div>

          <Timeline p={purchase} />

          {purchase.status === "succeeded" && (
            <Facts
              items={[
                ...(purchase.paid_kopecks ? ([["Оплачено", <span className="tabular">{formatKopecks(purchase.paid_kopecks)}</span>]] as [string, ReactNode][]) : []),
                ...(purchase.received_kopecks
                  ? ([["Пришло на кошелёк", <span className="tabular">{formatKopecks(purchase.received_kopecks)}</span>]] as [string, ReactNode][])
                  : []),
                ...(purchase.paid_kopecks && purchase.received_kopecks
                  ? ([["Комиссия ЮMoney", <span className="tabular">{formatKopecks(purchase.paid_kopecks - purchase.received_kopecks)}</span>]] as [string, ReactNode][])
                  : []),
                ...(purchase.operation_id ? ([["Операция", <span className="tabular break">{purchase.operation_id}</span>]] as [string, ReactNode][]) : []),
                ...(purchase.paid_credits !== undefined ? ([["Песен на тестовом балансе", <span className="tabular">{purchase.paid_credits}</span>]] as [string, ReactNode][]) : []),
              ]}
            />
          )}

          {checkNote && (
            <div className={`banner ${purchase.status === "succeeded" ? "banner-ok" : ""}`} role="status">
              {purchase.status === "succeeded" ? <IconCheck width={18} height={18} /> : <IconSearch width={18} height={18} />}
              <div>{checkNote}</div>
            </div>
          )}

          <div className="step-actions">
            {purchase.status === "pending" && purchase.confirmation_url && (
              <a className="btn btn-primary" href={purchase.confirmation_url} target="_blank" rel="noopener">
                <IconExternal width={16} height={16} />
                Страница оплаты
              </a>
            )}
            {purchase.status !== "succeeded" && (
              <button type="button" className="btn btn-secondary" onClick={check} disabled={checking}>
                <IconSearch width={16} height={16} />
                {checking ? "Ищем оплату…" : "Проверить оплату"}
              </button>
            )}
            <button type="button" className="btn btn-plain" onClick={reset}>
              {purchase.status === "pending" ? "Отменить слежение" : "Новая оплата"}
            </button>
          </div>
        </div>
      )}
    </section>
  );
}

function Timeline({ p }: { p: TestPurchase }) {
  const paid = p.status === "succeeded";
  const expired = p.status === "canceled";
  const items: { state: "done" | "current" | "todo" | "failed"; title: string; text: string }[] = [
    { state: "done", title: "Платёж создан", text: `Метка ${p.id.slice(0, 8)}… — по ней ЮMoney свяжет перевод с покупкой` },
    {
      state: paid ? "done" : expired ? "failed" : "current",
      title: "Оплата на странице ЮMoney",
      text: paid ? "Деньги отправлены" : expired ? "Сутки без оплаты — страница закрыта. Если деньги всё же придут, песни зачислятся" : "Откройте страницу оплаты и заплатите картой или кошельком",
    },
    {
      state: paid ? "done" : expired ? "todo" : "current",
      title: "Подтверждение",
      text: paid ? confirmedText(p) : "Ждём уведомление от ЮMoney или автопроверку истории",
    },
    {
      state: paid ? "done" : "todo",
      title: "Зачисление",
      text: paid ? `+${p.generations} ${plural(p.generations, "песня", "песни", "песен")} на баланс` : `${p.generations} ${plural(p.generations, "песня", "песни", "песен")} после подтверждения`,
    },
  ];
  return (
    <ol className="timeline">
      {items.map((item) => (
        <li key={item.title} className={`tl-item tl-${item.state}`}>
          <span className="tl-dot" aria-hidden="true">
            {item.state === "done" ? <IconCheck /> : item.state === "current" ? <IconClock /> : item.state === "failed" ? <IconAlert /> : null}
          </span>
          <div className="tl-text">
            <div className="tl-title">{item.title}</div>
            <div className="tl-sub">{item.text}</div>
          </div>
        </li>
      ))}
    </ol>
  );
}

function confirmedText(p: Purchase) {
  const by =
    p.confirmed_by === "notification"
      ? "HTTP-уведомлением ЮMoney"
      : p.confirmed_by === "history"
        ? "по истории операций"
        : "провайдером";
  return `Подтверждено ${by}${p.paid_at ? `, ${formatAgo(p.paid_at)}` : ""}`;
}

const CONFIRMED_SHORT: Record<NonNullable<Purchase["confirmed_by"]>, string> = {
  notification: "по уведомлению",
  history: "по истории операций",
  provider: "провайдером",
};

function PurchaseStatus({ p }: { p: Purchase }) {
  if (p.status === "succeeded") return <StatusBadge ok okText="Оплачено" />;
  if (p.status === "canceled")
    return (
      <span className="chip">
        <IconMinus /> Не оплачено
      </span>
    );
  return <WaitBadge>Ждём оплату</WaitBadge>;
}

/* ---------- Journal ---------- */

const KIND_TITLE: Record<PaymentEvent["kind"], string> = {
  notification: "Уведомление",
  test_notification: "Тестовое уведомление",
  bad_signature: "Неверная подпись",
  auto_check: "Автопроверка",
  manual_check: "Проверка вручную",
  status_check: "Проверка статуса",
  wallet: "Настройки",
};

function Journal({ events, onRefresh }: { events: PaymentEvent[] | null; onRefresh: () => void }) {
  const [all, setAll] = useState<PaymentEvent[] | null>(null);
  const items = all ?? events;
  const [now, setNow] = useState(Date.now());
  usePolling(() => setNow(Date.now()), 30000);

  const showMore = () => api.paymentEvents(200).then((r) => setAll(r.items)).catch(() => {});

  return (
    <section className={`card ${events === null ? "loading" : ""}`}>
      <div className="card-head">
        <div>
          <h2 className="card-title">Журнал оплат</h2>
          <div className="card-sub">Каждое уведомление и проверка — с результатом</div>
        </div>
        <button
          type="button"
          className="icon-btn"
          onClick={() => {
            setAll(null);
            onRefresh();
          }}
          aria-label="Обновить журнал"
        >
          <IconRefresh width={20} height={20} />
        </button>
      </div>
      {items && items.length === 0 ? (
        <Empty title="Пока пусто">Здесь появятся уведомления ЮMoney, проверки оплаты и изменения настроек.</Empty>
      ) : (
        <ul className="journal">
          {(items ?? []).map((e) => (
            <li key={e.id} className={`journal-item journal-${e.result}`}>
              <span className="journal-icon" aria-hidden="true">
                {e.result === "credited" || e.result === "ok" ? (
                  <IconCheck />
                ) : e.result === "pending" ? (
                  <IconClock />
                ) : e.result === "ignored" ? (
                  <IconMinus />
                ) : (
                  <IconAlert />
                )}
              </span>
              <div className="journal-text">
                <div className="journal-title">
                  {KIND_TITLE[e.kind] ?? e.kind}
                  {e.amount_kopecks ? <span className="tabular journal-amount"> · {formatKopecks(e.amount_kopecks)}</span> : null}
                </div>
                <div className="journal-message">{e.message}</div>
                {(e.operation_id || e.purchase_id) && (
                  <div className="journal-meta tabular">
                    {e.operation_id && `операция ${e.operation_id}`}
                    {e.operation_id && e.purchase_id && " · "}
                    {e.purchase_id && `покупка ${e.purchase_id.slice(0, 8)}…`}
                  </div>
                )}
              </div>
              <time className="journal-time" dateTime={e.created_at} title={formatDateTime(e.created_at)}>
                {formatAgo(e.created_at, now)}
              </time>
            </li>
          ))}
        </ul>
      )}
      {!all && events && events.length >= 30 && (
        <button type="button" className="btn btn-plain btn-block" onClick={showMore}>
          Показать больше
        </button>
      )}
    </section>
  );
}

/* ---------- Recent purchases ---------- */

function RecentPurchases({ purchases, onChanged }: { purchases: Purchase[] | null; onChanged: () => void }) {
  const toast = useToast();
  const [checking, setChecking] = useState<string | null>(null);

  const check = async (p: Purchase) => {
    setChecking(p.id);
    try {
      const res = await api.checkPurchase(p.id);
      toast(res.message);
      onChanged();
    } catch (e) {
      toast(errorText(e, "Проверка не удалась"));
    } finally {
      setChecking(null);
    }
  };

  const paidToday = useMemo(
    () => (purchases ?? []).filter((p) => p.status === "succeeded" && !p.is_test && p.paid_at && new Date(p.paid_at).toDateString() === new Date().toDateString()).length,
    [purchases],
  );

  return (
    <section className={`card ${purchases === null ? "loading" : ""}`}>
      <div className="card-head">
        <div>
          <h2 className="card-title">Последние покупки</h2>
          <div className="card-sub">
            Оплачено сегодня: {paidToday}. Если покупатель пишет «оплатил, а песен нет» — нажмите «Проверить».
          </div>
        </div>
      </div>
      {purchases && purchases.length === 0 ? (
        <Empty title="Покупок ещё не было">Здесь появятся оплаты из приложения и тестовые оплаты.</Empty>
      ) : (
        <div className="row-list">
          {(purchases ?? []).map((p) => (
            <div className="row purchase-row" key={p.id}>
              <div className="row-main">
                <div className="row-title">
                  {p.title} · <span className="tabular">{formatKopecks(p.amount_kopecks)}</span>
                  {p.is_test && <span className="chip chip-accent purchase-test">Тест</span>}
                </div>
                <div className="row-sub">
                  {formatDateTime(p.created_at)}
                  {p.status === "succeeded" && p.confirmed_by ? ` · ${CONFIRMED_SHORT[p.confirmed_by]}` : ""}
                  {p.status === "succeeded" && p.received_kopecks ? ` · пришло ${formatKopecks(p.received_kopecks)}` : ""}
                </div>
              </div>
              <div className="purchase-side">
                <PurchaseStatus p={p} />
                {p.status !== "succeeded" && (
                  <button type="button" className="btn btn-secondary btn-small" onClick={() => check(p)} disabled={checking === p.id}>
                    {checking === p.id ? "Ищем…" : "Проверить"}
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

/* ---------- helpers ---------- */

function providerTitle(provider?: string) {
  switch (provider) {
    case "yoomoney":
      return "ЮMoney · личный кошелёк";
    case "yookassa":
      return "ЮKassa";
    case "disabled":
      return "Оплата выключена";
    default:
      return "Оплата";
  }
}

function maskWallet(wallet: string) {
  return wallet.length > 8 ? `${wallet.slice(0, 4)} ···· ${wallet.slice(-4)}` : wallet;
}

function latest(...dates: (string | undefined)[]) {
  return (dates.filter(Boolean) as string[]).sort((a, b) => new Date(a).getTime() - new Date(b).getTime()).at(-1);
}

/** A bad signature after the last valid notification means the stored secret is wrong. */
function badSignatureIsLatest(ym: YooMoneyStatus) {
  if (!ym.last_bad_signature_at) return false;
  const lastGood = latest(ym.last_notification_at, ym.last_test_notification_at);
  return !lastGood || new Date(ym.last_bad_signature_at).getTime() > new Date(lastGood).getTime();
}
