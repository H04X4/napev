# Деплой

Сборка идёт на вашем Mac, на сервер уезжают только бинарники и статика. На
сервере не нужны Go, Node и исходники.

## Что нужно

- Ubuntu 22.04+ (или Debian 12+), root по SSH
- домен, A-запись которого смотрит на сервер
- локально: Go 1.26+, Node 20+, `ssh`, `rsync`/`tar`
- ключ `~/.ssh/napev_server` (или свой через `KEY=…`)

## Первый запуск сервера

```bash
apt update && apt install -y postgresql nginx certbot python3-certbot-nginx curl
systemctl enable --now postgresql nginx
```

DNS должен уже указывать на сервер. Сертификат выпускается один раз:

```bash
certbot --nginx -d example.com -d www.example.com
```

Дальше всё делает `deploy/deploy.sh`: создаёт пользователя `napev`, базы
`napev_*`, конфиги в `/etc/napev`, systemd-юниты, nginx и таймер бэкапов.

## Переменные деплоя

| Переменная | Обязательна | По умолчанию | Смысл |
|---|---|---|---|
| `SERVER` | да | — | `root@203.0.113.10` |
| `KEY` | нет | `~/.ssh/napev_server` | приватный ключ |
| `DOMAIN` | нет | `localhost` | домен для nginx и проверки |
| `PUBLIC_URL` | нет | `https://$DOMAIN` | внешняя проверка после деплоя |

```bash
SERVER=root@203.0.113.10 DOMAIN=example.com ./deploy/deploy.sh
```

## Что происходит

1. `go vet` и `go test` для всех сервисов.
2. Сборка шести бинарников под `linux/amd64`.
3. Сборка админки (`vite build --base=/admin/`).
4. Юридические страницы (`terms`, `privacy`) — если в них не осталось
   `[ЗАПОЛНИТЬ]`.
5. Загрузка релиза в `/opt/napev/releases/<version>`.
6. `setup.sh` на сервере: базы, конфиги, systemd, nginx.
7. Переключение симлинка `current`, рестарт, проверка `/healthz` всех сервисов.
8. Откат на прошлый релиз, если хоть один сервис не поднялся.

Хранятся пять последних релизов.

## Секреты

В репозитории секретов нет. При первом деплое генерируются:

- `JWT_SECRET`, `INTERNAL_TOKEN`, `BILLING_SECRET_KEY`
- пароль роли Postgres (`/etc/napev/.db_password`)
- пароль администратора (`ADMIN_PASSWORD` в `/etc/napev/auth.env`)

Ключи VK ID, Яндекс ID, ЮMoney и ЮKassa вписываются в `/etc/napev/*.env` или в
админке. Файлы конфигов — `root:napev 640`, читать их может только сервис.

## Бэкапы

`napev-backup.timer` раз в сутки снимает `pg_dump` всех баз в
`/var/backups/napev/<дата>/`. Проверить:

```bash
systemctl list-timers napev-backup.timer
ls -lh /var/backups/napev/
```

## Откат

```bash
./deploy/deploy.sh rollback
```

Или вручную:

```bash
ls /opt/napev/releases
ln -sfn /opt/napev/releases/<версия> /opt/napev/current
systemctl restart napev.target
```

## Диагностика

```bash
systemctl status 'napev@*'
journalctl -u 'napev@gateway' -n 100 --no-pager
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS https://example.com/healthz
nginx -t
```

Логи сервисов — JSON в journald. Если `gateway` жив, а ручка отдаёт `502`,
смотрите конкретный сервис: `napev@auth`, `napev@billing` и т.д.

## Безопасность

- Наружу открыты только `22`, `80`, `443`; сервисы слушают `127.0.0.1`.
- `gateway` проверяет JWT и ограничивает частоту запросов.
- Внутренние ручки (`/internal/...`) доступны только с внутренним токеном.
- Не коммитьте `.env`, `android/signing.properties`, `*.jks`, `*.keystore`.
