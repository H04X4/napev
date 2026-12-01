import { useEffect, useRef, useState } from "react";
import { api, ApiError } from "../../api/client";
import type { Catalog, TestSong, TestSongRequest } from "../../api/types";
import { Empty, Toggle, useToast } from "../../components/Controls";
import { IconAlert, IconCheck, IconClock } from "../../components/Icons";
import { formatDuration } from "../../lib/format";
import { StatusBadge } from "./shared";

const STAGES: { key: TestSong["status"]; label: string }[] = [
  { key: "queued", label: "Очередь" },
  { key: "writing_lyrics", label: "Текст" },
  { key: "composing", label: "Музыка" },
  { key: "ready", label: "Готово" },
];

export function SongLab() {
  const toast = useToast();
  const [catalog, setCatalog] = useState<Catalog | null>(null);
  const [form, setForm] = useState<TestSongRequest>({
    occasion: "birthday",
    genre: "pop",
    voice: "female",
    mood: "joyful",
    recipient_name: "Анна",
    details: "Любит горы и котов, смеётся громче всех",
    custom_lyrics: "",
  });
  const [ownLyrics, setOwnLyrics] = useState(false);
  const [busy, setBusy] = useState(false);
  const [song, setSong] = useState<TestSong | null>(null);
  const [now, setNow] = useState(Date.now());
  const timer = useRef<number>(0);

  useEffect(() => {
    api.catalog().then(setCatalog).catch(() => {});
  }, []);

  // Poll the song until it finishes; tick a clock for the elapsed time.
  useEffect(() => {
    if (!song || song.status === "ready" || song.status === "failed") return;
    const poll = window.setInterval(() => {
      api.testSong(song.id).then(setSong).catch(() => {});
    }, 3000);
    timer.current = window.setInterval(() => setNow(Date.now()), 1000);
    return () => {
      window.clearInterval(poll);
      window.clearInterval(timer.current);
    };
  }, [song?.id, song?.status]);

  const submit = async () => {
    setBusy(true);
    try {
      const created = await api.createTestSong({ ...form, custom_lyrics: ownLyrics ? form.custom_lyrics : "" });
      setSong(created);
      setNow(Date.now());
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось запустить генерацию");
    } finally {
      setBusy(false);
    }
  };

  const select = (label: string, key: keyof TestSongRequest, items: Catalog["genres"] | undefined) => (
    <label className="field">
      <span className="field-label">{label}</span>
      <select className="input" value={form[key]} onChange={(e) => setForm({ ...form, [key]: e.target.value })}>
        {(items ?? []).map((i) => (
          <option key={i.slug} value={i.slug}>
            {i.emoji} {i.title}
          </option>
        ))}
      </select>
    </label>
  );

  const finished = song && (song.status === "ready" || song.status === "failed");
  const elapsed = song ? Math.max(0, Math.round(((finished && song.completed_at ? new Date(song.completed_at).getTime() : now) - new Date(song.created_at).getTime()) / 1000)) : 0;
  const stageIndex = song ? STAGES.findIndex((s) => s.key === song.status) : -1;

  return (
    <section className="card">
      <div className="card-head">
        <div>
          <h2 className="card-title">Генерация песни</h2>
          <div className="card-sub">Настоящий запуск: текст → музыка → сохранение файла. Лимиты не тратятся, в аналитику не попадает.</div>
        </div>
      </div>

      <div className="lab">
        <div className="stack">
          <div className="grid" style={{ gridTemplateColumns: "repeat(auto-fit, minmax(140px, 1fr))" }}>
            {select("Повод", "occasion", catalog?.occasions)}
            {select("Жанр", "genre", catalog?.genres)}
            {select("Голос", "voice", catalog?.voices)}
            {select("Настроение", "mood", catalog?.moods)}
          </div>
          <label className="field">
            <span className="field-label">Кому</span>
            <input className="input" value={form.recipient_name} maxLength={40} onChange={(e) => setForm({ ...form, recipient_name: e.target.value })} />
          </label>
          <div className="row" style={{ padding: "4px 0" }}>
            <div className="row-main">
              <div className="row-title">Свой текст</div>
              <div className="row-sub">Иначе текст напишет генератор по рассказу</div>
            </div>
            <Toggle label="Свой текст" checked={ownLyrics} onChange={setOwnLyrics} />
          </div>
          {ownLyrics ? (
            <label className="field">
              <span className="field-label">Текст песни</span>
              <textarea
                className="input"
                rows={8}
                value={form.custom_lyrics}
                placeholder={"[Verse 1]\n…\n[Chorus]\n…"}
                onChange={(e) => setForm({ ...form, custom_lyrics: e.target.value })}
              />
            </label>
          ) : (
            <label className="field">
              <span className="field-label">Рассказ о человеке</span>
              <textarea className="input" rows={3} maxLength={600} value={form.details} onChange={(e) => setForm({ ...form, details: e.target.value })} />
            </label>
          )}
          <div>
            <button type="button" className="btn btn-primary btn-large" onClick={submit} disabled={busy || (song !== null && !finished)}>
              {busy ? "Запускаем…" : song && !finished ? "Идёт генерация…" : "Сгенерировать песню"}
            </button>
          </div>
        </div>

        <div className="lab-result">
          {!song ? (
            <Empty title="Результат появится здесь">Статус, время генерации, плеер и текст.</Empty>
          ) : (
            <div className="stack">
              <div className="stages" aria-label="Этапы генерации">
                {STAGES.map((stage, i) => {
                  const failedHere = song.status === "failed";
                  const done = !failedHere && (i < stageIndex || song.status === "ready");
                  const current = !failedHere && i === stageIndex && song.status !== "ready";
                  return (
                    <span key={stage.key} className={`stage ${done ? "stage-done" : ""} ${current ? "stage-current" : ""}`}>
                      {done ? <IconCheck /> : current ? <IconClock /> : null}
                      {stage.label}
                    </span>
                  );
                })}
              </div>
              <div className="row" style={{ padding: 0, border: 0 }}>
                <div className="row-main">
                  <div className="row-title">{song.title || "Без названия"}</div>
                  <div className="row-sub tabular">
                    {formatDuration(elapsed)} с момента запуска{song.duration_sec ? ` · трек ${formatDuration(song.duration_sec)}` : ""}
                  </div>
                </div>
                {song.status === "ready" ? (
                  <StatusBadge ok okText="Готово" />
                ) : song.status === "failed" ? (
                  <StatusBadge ok={false} badText="Не получилось" />
                ) : (
                  <span className="chip chip-warn">
                    <IconClock /> В работе
                  </span>
                )}
              </div>
              {song.status === "failed" && (
                <div className="banner banner-error" role="alert">
                  <IconAlert width={18} height={18} />
                  <div>{song.error || "Провайдер вернул ошибку"}</div>
                </div>
              )}
              {song.status === "ready" && song.audio_url && (
                <>
                  <audio className="player" controls preload="metadata" src={song.audio_url} />
                  <a className="btn btn-secondary" href={song.audio_url} download>
                    Скачать файл
                  </a>
                </>
              )}
              {song.lyrics && <pre className="lyrics">{song.lyrics}</pre>}
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
