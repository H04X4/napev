package http

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"strconv"

	"napev/pkg/id"
	"napev/services/billing/internal/domain"
)

// Browser pages opened from the app in a Custom Tab: the payment page (a card form
// hosted by YooMoney) and the "payment finished" page that returns to the app.

var pageTemplate = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#F2F2F7" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="#000000" media="(prefers-color-scheme: dark)">
<title>{{.Title}}</title>
<style>
  :root {
    --bg:#F2F2F7; --card:#FFFFFF; --sunken:#F2F2F7; --ink:#1D1D1F; --muted:#6E6E73; --line:rgba(60,60,67,.14);
    --accent:#D4205C; --accent-2:#FF7A45; --accent-ink:#B0174C; --good:#1F8A3A; --good-soft:rgba(31,138,58,.12);
    --warn:#A15C00; --warn-soft:rgba(255,159,10,.16); --glow:rgba(255,95,109,.22);
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg:#000; --card:#1C1C1E; --sunken:#2C2C2E; --ink:#F5F5F7; --muted:#98989F; --line:rgba(84,84,88,.55);
      --accent:#E0336B; --accent-ink:#FF6B98; --good:#30D158; --good-soft:rgba(48,209,88,.16);
      --warn:#FFB340; --warn-soft:rgba(255,159,10,.18); --glow:rgba(224,51,107,.28);
    }
  }
  * { box-sizing:border-box; }
  html { -webkit-text-size-adjust:100%; }
  body {
    margin:0; min-height:100vh; min-height:100dvh; display:flex; flex-direction:column; align-items:center; justify-content:center;
    padding:max(24px, env(safe-area-inset-top)) 16px max(24px, env(safe-area-inset-bottom));
    font:17px/1.45 -apple-system, BlinkMacSystemFont, "SF Pro Text", Roboto, system-ui, sans-serif;
    color:var(--ink); background:radial-gradient(120% 60% at 50% -10%, var(--glow), transparent 60%) var(--bg);
  }
  main { width:100%; max-width:400px; }
  .brand { display:flex; align-items:center; justify-content:center; gap:10px; margin:0 0 18px; font-weight:700; font-size:16px; letter-spacing:-.01em; }
  .brand svg { width:32px; height:32px; }
  .card { background:var(--card); border-radius:28px; padding:24px 20px 20px; box-shadow:0 1px 2px rgba(0,0,0,.04), 0 12px 40px rgba(0,0,0,.06); }
  h1 { font-size:24px; line-height:1.2; letter-spacing:-.02em; margin:0; }
  p { margin:0; }
  .muted { color:var(--muted); font-size:15px; }
  .product { display:flex; align-items:center; gap:14px; }
  .cover { flex:none; width:64px; height:64px; border-radius:18px; display:grid; place-items:center;
           background:linear-gradient(135deg, var(--accent-2), var(--accent)); color:#fff; }
  .cover svg { width:34px; height:34px; }
  .eyebrow { font-size:12px; font-weight:600; letter-spacing:.04em; text-transform:uppercase; color:var(--muted); }
  .total { display:flex; align-items:baseline; justify-content:space-between; gap:12px; margin:20px 0 16px; padding:14px 16px;
           border-radius:16px; background:var(--sunken); }
  .total strong { font-size:32px; letter-spacing:-.02em; font-variant-numeric:tabular-nums; }
  .button { display:flex; align-items:center; justify-content:center; gap:10px; width:100%; min-height:54px; border:0; border-radius:16px;
            font:inherit; font-weight:600; font-size:17px; text-decoration:none; cursor:pointer;
            color:#fff; background:linear-gradient(135deg, var(--accent-2) -30%, var(--accent) 70%);
            box-shadow:0 8px 24px var(--glow); transition:transform .12s, opacity .2s; -webkit-tap-highlight-color:transparent; }
  .button:active { transform:scale(.98); }
  .button[disabled] { opacity:.6; }
  .button svg { width:22px; height:22px; }
  .button.plain { background:var(--sunken); color:var(--ink); box-shadow:none; }
  .perks { list-style:none; margin:18px 0 0; padding:0; display:grid; gap:12px; }
  .perks li { display:flex; gap:12px; align-items:flex-start; font-size:15px; }
  .perks svg { flex:none; width:22px; height:22px; color:var(--accent-ink); margin-top:1px; }
  .fine { margin-top:18px; font-size:13px; color:var(--muted); text-align:center; }
  .fine a { color:var(--accent-ink); }
  .state { text-align:center; padding:28px 20px 20px; }
  .badge { width:76px; height:76px; margin:0 auto 18px; border-radius:50%; display:grid; place-items:center; }
  .badge svg { width:40px; height:40px; }
  .badge.ok { background:var(--good-soft); color:var(--good); }
  .badge.wait, .badge.pending { background:var(--warn-soft); color:var(--warn); }
  .badge.warn { background:var(--warn-soft); color:var(--warn); }
  .state h1 { margin-bottom:8px; }
  .state p { margin-bottom:22px; }
  .spin { animation:spin 1s linear infinite; transform-origin:center; }
  .pop { animation:pop .5s cubic-bezier(.2,.8,.2,1.2) both; }
  @keyframes spin { to { transform:rotate(360deg); } }
  @keyframes pop { from { transform:scale(.6); opacity:0; } }
  @media (prefers-reduced-motion: reduce) { .spin, .pop { animation:none; } }
</style>
</head>
<body><main>
<div class="brand">
  <svg viewBox="0 0 108 108" aria-hidden="true"><defs><linearGradient id="bg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#FF8A5B"/><stop offset=".5" stop-color="#E0336B"/><stop offset="1" stop-color="#7E1A57"/></linearGradient></defs><rect width="108" height="108" rx="24" fill="url(#bg)"/><circle cx="54" cy="58" r="30" fill="#141418"/><circle cx="54" cy="58" r="11" fill="#FFB547"/><circle cx="54" cy="58" r="2.4" fill="#141418"/></svg>
  Напев на праздник
</div>
{{.Body}}
</main>{{.Script}}</body>
</html>`))

type pageData struct {
	Title  string
	Body   template.HTML
	Script template.HTML
}

// Icons (stroke, 24px) used on the pages.
var icons = map[string]template.HTML{
	"note":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/></svg>`,
	"card":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2.5" y="5" width="19" height="14" rx="3"/><path d="M2.5 10h19M6.5 15h4"/></svg>`,
	"lock":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="4.5" y="10.5" width="15" height="10" rx="2.5"/><path d="M8 10.5V7.5a4 4 0 0 1 8 0v3"/></svg>`,
	"bolt":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M13 2 4.5 13.5H12L11 22l8.5-11.5H12L13 2Z"/></svg>`,
	"chat":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12a8 8 0 0 1-11.6 7.1L4 20.5l1.4-4.9A8 8 0 1 1 21 12Z"/></svg>`,
	"ok":      `<svg class="pop" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12.5 10 17l9-10"/></svg>`,
	"wait":    `<svg class="spin" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" aria-hidden="true"><path d="M12 3a9 9 0 1 0 9 9"/></svg>`,
	"pending": `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>`,
	"warn":    `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 8v5M12 16.5h.01"/><circle cx="12" cy="12" r="9"/></svg>`,
	"arrow":   `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M5 12h14M13 6l6 6-6 6"/></svg>`,
}

func (h *Handler) render(w http.ResponseWriter, title string, body *template.Template, data any, script template.HTML) {
	h.renderWithFormTarget(w, title, body, data, script, "")
}

// renderWithFormTarget lets a page post a form to an external origin (the YooMoney form).
func (h *Handler) renderWithFormTarget(w http.ResponseWriter, title string, body *template.Template, data any, script template.HTML, formTarget string) {
	var buf bytes.Buffer
	if err := body.Execute(&buf, data); err != nil {
		h.log.Error("render page", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; form-action 'self' "+formTarget)
	w.Header().Set("Referrer-Policy", "no-referrer")
	_ = pageTemplate.Execute(w, pageData{Title: title, Body: template.HTML(buf.String()), Script: script})
}

// --- payment page ----------------------------------------------------------

var payBody = template.Must(template.New("pay").Parse(`
<section class="card">
  <div class="product">
    <div class="cover">{{.Icons.note}}</div>
    <div>
      <div class="eyebrow">Пакет песен</div>
      <h1>{{.Purchase.Title}}</h1>
      <p class="muted">{{.PerSong}} за песню · не сгорают</p>
    </div>
  </div>
  <div class="total"><span class="muted">К оплате</span><strong>{{.Purchase.AmountLabel}}</strong></div>
  <form method="post" action="{{.Action}}" onsubmit="var b=this.querySelector('button');b.disabled=true;b.lastChild.textContent=' Открываем оплату…'">
    {{range $name, $value := .Fields}}<input type="hidden" name="{{$name}}" value="{{$value}}">{{end}}
    <input type="hidden" name="paymentType" value="AC">
    <button class="button" type="submit">{{.Icons.card}}<span>Оплатить картой {{.Purchase.AmountLabel}}</span></button>
  </form>
  <ul class="perks">
    <li>{{.Icons.lock}}<span>Данные карты вводятся на защищённой странице ЮMoney — мы их не видим и не храним</span></li>
    <li>{{.Icons.bolt}}<span>{{.Purchase.Generations}} {{.SongsWord}} появятся на балансе сразу после оплаты</span></li>
    <li>{{.Icons.chat}}<span>Если что-то пошло не так, песни зачислятся автоматически — или напишите нам</span></li>
  </ul>
  <p class="fine">Нажимая «Оплатить», вы принимаете <a href="/terms">пользовательское соглашение</a></p>
</section>`))

// payPage hosts the YooMoney card form for a purchase.
func (h *Handler) payPage(w http.ResponseWriter, r *http.Request) {
	purchaseID := r.PathValue("id")
	if !id.Valid(purchaseID) {
		http.NotFound(w, r)
		return
	}
	p, form, err := h.svc.YooMoneyPayForm(r.Context(), purchaseID)
	if err != nil {
		if errors.Is(err, domain.ErrPaymentsOff) {
			h.renderMessage(w, "Оплата", toneWarn, "Оплата временно недоступна", "Попробуйте чуть позже — мы уже разбираемся.", nil)
			return
		}
		http.NotFound(w, r)
		return
	}
	if p.Status != domain.PurchasePending {
		http.Redirect(w, r, "/v1/billing/return?purchase_id="+p.ID, http.StatusSeeOther)
		return
	}
	perSong := p.AmountKopecks
	if p.Generations > 0 {
		perSong = (p.AmountKopecks + p.Generations/2) / p.Generations
	}
	h.renderWithFormTarget(w, "Оплата — Напев", payBody, map[string]any{
		"Purchase":  p,
		"PerSong":   domain.FormatRub(perSong),
		"SongsWord": pluralRu(p.Generations, "песня", "песни", "песен"),
		"Action":    form.Action,
		"Fields":    form.Fields,
		"Icons":     icons,
	}, "", "https://yoomoney.ru")
}

// --- return page -------------------------------------------------------------

// returnChecks is how many times the page re-checks a pending payment (every 3 s).
const returnChecks = 20

var redirectScript = template.Must(template.New("redirect").Parse(`<script>setTimeout(function(){location.href={{.}}},1500)</script>`))

var recheckScript = template.Must(template.New("recheck").Parse(`<script>setTimeout(function(){location.replace({{.}})},3000)</script>`))

// returnPage is where YooMoney sends the buyer back. While the payment is being
// confirmed it re-checks itself for about a minute, then hands over to the app.
func (h *Handler) returnPage(w http.ResponseWriter, r *http.Request) {
	purchaseID := r.URL.Query().Get("purchase_id")
	if !id.Valid(purchaseID) {
		http.NotFound(w, r)
		return
	}
	p, err := h.svc.PublicPurchase(r.Context(), purchaseID)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	check, _ := strconv.Atoi(r.URL.Query().Get("check"))
	paid := p.Status == domain.PurchaseSucceeded
	pending := p.Status == domain.PurchasePending

	if p.IsTest {
		switch {
		case paid:
			h.renderMessage(w, "Напев", toneOK, "Тестовая оплата прошла", "Вернитесь в админку — там уже виден результат.", nil)
		default:
			h.renderMessage(w, "Напев", toneWait, "Ждём подтверждения", "Статус обновится на странице «Проверка» в админке.", nil)
		}
		return
	}

	deepLink := template.URL(h.svc.AppReturnURL(purchaseID))
	back := &pageAction{Label: "Вернуться в приложение", Href: deepLink}
	var script bytes.Buffer
	switch {
	case paid:
		_ = redirectScript.Execute(&script, string(deepLink))
		h.renderMessageScript(w, "Оплата прошла — Напев", toneOK, "Оплата прошла",
			"+"+strconv.Itoa(p.Generations)+" "+pluralRu(p.Generations, "песня", "песни", "песен")+" на балансе. Возвращаем вас в приложение…", back, template.HTML(script.String()))
	case pending && check < returnChecks:
		next := "/v1/billing/return?purchase_id=" + purchaseID + "&check=" + strconv.Itoa(check+1)
		_ = recheckScript.Execute(&script, next)
		back.Plain = true
		back.Label = "Вернуться, не дожидаясь"
		h.renderMessageScript(w, "Проверяем оплату — Напев", toneWait, "Проверяем оплату…",
			"Обычно это занимает несколько секунд. Не закрывайте страницу.", back, template.HTML(script.String()))
	case pending:
		h.renderMessage(w, "Напев", tonePending, "Оплата ещё подтверждается",
			"Как только ЮMoney подтвердит перевод, песни зачислятся сами, а мы пришлём уведомление.", back)
	default:
		back.Label = "Вернуться и попробовать снова"
		h.renderMessage(w, "Напев", toneWarn, "Оплата не завершена", "Деньги не списаны. Можно вернуться в приложение и попробовать ещё раз.", back)
	}
}

// --- message page ------------------------------------------------------------

const (
	toneOK      = "ok"
	toneWait    = "wait"    // still checking (spinner)
	tonePending = "pending" // stopped checking, will be credited later
	toneWarn    = "warn"
)

type pageAction struct {
	Label string
	Href  template.URL
	Plain bool
}

var messageBody = template.Must(template.New("message").Parse(`
<section class="card state" role="status">
  <div class="badge {{.Tone}}">{{.Icon}}</div>
  <h1>{{.Title}}</h1>
  <p class="muted">{{.Text}}</p>
  {{with .Action}}<a class="button{{if .Plain}} plain{{end}}" href="{{.Href}}"><span>{{.Label}}</span></a>{{end}}
</section>`))

func (h *Handler) renderMessage(w http.ResponseWriter, pageTitle, tone, title, text string, action *pageAction) {
	h.renderMessageScript(w, pageTitle, tone, title, text, action, "")
}

func (h *Handler) renderMessageScript(w http.ResponseWriter, pageTitle, tone, title, text string, action *pageAction, script template.HTML) {
	h.render(w, pageTitle, messageBody, map[string]any{
		"Tone": tone, "Icon": icons[tone], "Title": title, "Text": text, "Action": action,
	}, script)
}

func pluralRu(n int, one, few, many string) string {
	m10, m100 := n%10, n%100
	switch {
	case m10 == 1 && m100 != 11:
		return one
	case m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14):
		return few
	}
	return many
}
