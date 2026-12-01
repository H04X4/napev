# Android

Kotlin + Jetpack Compose, `minSdk 26`, `targetSdk 36`, package `ru.napev.app`.

## Локальная сборка

Нужны JDK 17+ и Android SDK. Скопируйте `local.properties.example` в
`android/local.properties` (файл не коммитится):

```properties
sdk.dir=/Users/you/Library/Android/sdk
napev.apiBaseUrl=http://10.0.2.2:8080
napev.vkClientId=...
napev.vkClientSecret=...
napev.yandexClientId=...
```

`10.0.2.2` — это хост из эмулятора. Для реального устройства укажите адрес
сервера, доступный по сети.

```bash
make android          # debug APK → apk/Napev-debug.apk
make android-release  # подписанные APK и AAB → apk/
```

Или напрямую:

```bash
cd android
./gradlew assembleDebug
./gradlew assembleRelease bundleRelease
```

## Подпись

Release подписывается ключом из `android/keystore.properties`:

```properties
storeFile=keystore/napev-release.jks
storePassword=...
keyAlias=...
keyPassword=...
```

Сам ключ (`*.jks`), `keystore.properties` и `signing.properties` в git не
попадают. **Бэкапьте ключ**: без него приложение нельзя обновить в RuStore.

## Вход через VK ID и Яндекс ID

1. Создайте приложение в кабинете VK ID и Яндекс ID.
2. Пропишите `napev.vkClientId`, `napev.vkClientSecret`,
   `napev.yandexClientId` в `android/local.properties`.
3. Для release-сборки те же значения должны быть доступны на CI/машине
   сборки: `build.gradle.kts` читает их из `local.properties` или переменных
   окружения (`NAPEV_VKCLIENTID` и т.п.).

Backend проверяет токены провайдеров через `auth`; клиентские секреты не
попадают в APK — только публичные идентификаторы.

## Публикация в RuStore

```bash
make android-release
```

В `apk/` появятся `Napev-1.0.0-release.apk` и `.aab`. В карточке RuStore нужны
иконка, скриншоты, описание и политика конфиденциальности (страница
`/privacy` на домене проекта). Возрастной рейтинг — 12+.

## Структура

```text
android/app/src/main/java/ru/napev/app/
├── data/          Retrofit-клиент, DataStore, репозитории
├── ui/            экраны Compose, тема, навигация
├── playback/      ExoPlayer
└── auth/          VK ID и Яндекс ID
```

## Частые проблемы

| Симптом | Причина |
|---|---|
| `SDK location not found` | нет `android/local.properties` с `sdk.dir` |
| пустой экран каталога | неверный `napev.apiBaseUrl` или сервер недоступен |
| VK ID не открывается | не совпадает `vkClientId` / redirect scheme |
| release не подписан | нет `keystore.properties` или ключа |
