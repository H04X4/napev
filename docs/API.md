# API

Все запросы идут через `gateway` (`/v1/...`). Пользовательские ручки требуют
`Authorization: Bearer <access_token>`, админские — токен с аудиторией `admin`.

## Аутентификация

| Метод | Путь | Тело | Что делает |
|---|---|---|---|
| `POST` | `/v1/auth/vk` | `{"access_token":"…","device_id":"…"}` | вход через VK ID |
| `POST` | `/v1/auth/yandex` | `{"access_token":"…","device_id":"…"}` | вход через Яндекс ID |
| `POST` | `/v1/auth/refresh` | `{"refresh_token":"…"}` | новая пара токенов |
| `POST` | `/v1/auth/logout` | — | отзыв сессии |
| `GET` | `/v1/me` | — | профиль |
| `DELETE` | `/v1/me` | — | удаление аккаунта и песен |

```bash
curl -s https://HOST/v1/auth/vk \
  -H 'Content-Type: application/json' \
  -d '{"access_token":"vk_access_token","device_id":"phone-1"}'
```

Ответ: `access_token`, `refresh_token`, `expires_in`, профиль.

## Каталог и песни

| Метод | Путь | Что делает |
|---|---|---|
| `GET` | `/v1/catalog` | поводы, жанры, голоса, настроения |
| `POST` | `/v1/songs` | создать песню |
| `GET` | `/v1/songs` | список песен пользователя |
| `GET` | `/v1/songs/{id}` | статус и текст песни |
| `PATCH` | `/v1/songs/{id}` | избранное |
| `DELETE` | `/v1/songs/{id}` | удалить |
| `GET` | `/media/…` | готовое аудио |

```bash
curl -s https://HOST/v1/songs \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{
    "occasion": "birthday",
    "recipient_name": "Мама",
    "relation": "мама",
    "details": "Любит сад, пироги и Высоцкого",
    "genre": "pop",
    "voice": "female_warm",
    "mood": "tender"
  }'
```

`POST /v1/songs` списывает квоту и возвращает песню со статусом `queued`.
Дальше клиент опрашивает `GET /v1/songs/{id}`:

```text
queued → writing_lyrics → composing → ready
                                   ↘ failed
```

Если генерация не удалась, квота возвращается автоматически.

## Биллинг

| Метод | Путь | Что делает |
|---|---|---|
| `GET` | `/v1/billing/balance` | бесплатные и купленные песни |
| `GET` | `/v1/billing/packages` | пакеты |
| `POST` | `/v1/billing/purchases` | создать платёж |
| `GET` | `/v1/billing/purchases/{id}` | статус платежа |
| `GET` | `/v1/billing/pay/{id}` | страница оплаты |
| `GET` | `/v1/billing/return` | возврат в приложение |

Вебхуки провайдеров — публичные и проверяют подпись:

- `POST /v1/billing/webhooks/yoomoney`
- `POST /v1/billing/webhooks/yookassa`

## Аналитика и уведомления

| Метод | Путь | Что делает |
|---|---|---|
| `POST` | `/v1/events` | событие продукта |
| `GET` | `/v1/notifications` | уведомления |
| `POST` | `/v1/notifications/read` | отметить прочитанными |
| `PUT` | `/v1/notifications/settings` | настройки push |

## Админка

Вход: `POST /v1/admin/auth/login` (`{"email":"…","password":"…"}`).

| Раздел | Ручки |
|---|---|
| Аналитика | `GET /v1/admin/analytics/overview` |
| Каталог | `GET/POST/PUT/DELETE /v1/admin/catalog[/{id}]` |
| Песни | `GET /v1/admin/songs`, `POST /v1/admin/songs/test` |
| Биллинг | `GET/PUT /v1/admin/billing/settings`, `/packages`, `/purchases`, `/grants` |
| ЮMoney | `POST /v1/admin/billing/yoomoney/connect`, `/disconnect`, `/sync` |
| Рассылки | `GET/POST/DELETE /v1/admin/notifications[/broadcasts]` |
| Система | `GET /v1/admin/system` — здоровье всех сервисов |

## Ошибки

```json
{ "error": { "code": "invalid_request", "message": "Напишите, для кого песня" } }
```

| Код HTTP | Когда |
|---|---|
| `400` | неверные поля |
| `401` | нет или истёк токен |
| `402` | закончились песни |
| `403` | нет доступа (чужая песня, не админ) |
| `404` | объект не найден |
| `429` | слишком много запросов |
| `500` | внутренняя ошибка |
