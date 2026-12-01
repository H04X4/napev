import { useSearchParams } from "react-router-dom";
import { Segmented } from "../../components/Controls";
import { PageHead } from "../../layout/Shell";
import { Payments } from "./Payments";
import { Services } from "./Services";
import { SongLab } from "./SongLab";

const TABS = [
  { value: "payments", label: "Оплата" },
  { value: "songs", label: "Генерация" },
  { value: "services", label: "Сервисы" },
] as const;

type Tab = (typeof TABS)[number]["value"];

const SUBTITLES: Record<Tab, string> = {
  payments: "Приём оплаты, подтверждение и зачисление песен — с настоящими деньгами, но без влияния на выручку",
  songs: "Настоящая генерация без трат лимитов и без записи в аналитику",
  services: "Отвечает ли каждый сервис и какие провайдеры включены",
};

export function Check() {
  const [params, setParams] = useSearchParams();
  const raw = params.get("tab");
  const tab: Tab = TABS.some((t) => t.value === raw) ? (raw as Tab) : "payments";

  return (
    <>
      <PageHead title="Проверка" subtitle={SUBTITLES[tab]}>
        <Segmented
          label="Раздел проверки"
          value={tab}
          options={TABS.map((t) => ({ value: t.value, label: t.label }))}
          onChange={(next) => setParams(next === "payments" ? {} : { tab: next }, { replace: true })}
        />
      </PageHead>
      {tab === "payments" && <Payments />}
      {tab === "songs" && <SongLab />}
      {tab === "services" && <Services />}
    </>
  );
}
