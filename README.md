# Telegram Multi-Session Service

Сервис на Go для управления несколькими независимыми Telegram-сессиями через библиотеку `github.com/gotd/td`.

Сервис поднимает gRPC API и позволяет:
- создать новую Telegram-сессию;
- получить QR для авторизации;
- отправить текстовое сообщение через выбранную сессию;
- получать новые входящие сообщения по gRPC stream;
- удалить сессию и остановить связанный Telegram-клиент.

Состояние хранится только в памяти процесса.

## Возможности

- Несколько независимых Telegram-сессий внутри одного процесса.
- У каждой сессии свой `gotd` client.
- Входящие сообщения не сохраняются как история.
- Подписка на сообщения работает только в live-режиме: приходят новые события после подписки.
- Взаимодействие с сервисом выполняется через gRPC.

## Структура проекта

- [cmd/server/main.go]
  Точка входа. Читает конфигурацию из переменных окружения, создает менеджер сессий и запускает gRPC-сервер.

- [api/proto/telegram/v1/service.proto]
  Контракт gRPC API.

- [gen/telegram/v1]
  Сгенерированный protobuf и gRPC код.

- [internal/connection/types.go]
  Доменные типы: `Snapshot`, `User`, `IncomingMessage`, ошибки.

- [internal/connection/store.go]
  In-memory хранилище активных сессий.

- [internal/connection/runtime.go]
  Логика одной Telegram-сессии: запуск клиента, QR-авторизация, отправка и прием сообщений, подписки, остановка.

- [internal/connection/manager.go]
  Менеджер всех сессий. Через него создаются, ищутся, удаляются сессии и выполняются операции над ними.

- [internal/transport/grpc/server.go]
  gRPC-обработчики поверх `connection.Manager`.

## Основные сущности

- `Manager`
  Управляет набором Telegram-сессий и является основной точкой входа для верхнего слоя.

- `managedConnection`
  Внутренняя модель одной живой Telegram-сессии.

- `Snapshot`
  Публичное состояние сессии. Содержит `ID` сессии, `QRCode` и `User`.

- `IncomingMessage`
  Упрощенная модель входящего сообщения, которая отдается наружу через gRPC stream.

## Как работает сервис

### Создание сессии

1. Клиент вызывает `CreateSession`.
2. Сервис создает новую Telegram-сессию.
3. Если авторизации еще нет, запускается QR login flow.
4. В ответ возвращаются:
   - `session_id`
   - `qr_code`
5. Пользователь сканирует QR в Telegram: `Settings -> Devices -> Scan QR`.

### Отправка сообщения

1. Клиент вызывает `SendMessage`.
2. Сервис ищет сессию по `session_id`.
3. Через `gotd` отправляет сообщение в указанный `peer`.
4. Возвращает `message_id`.

### Получение сообщений

1. Клиент вызывает `SubscribeMessages`.
2. Сервис создает подписку на новые сообщения выбранной сессии.
3. Новые входящие сообщения отправляются в gRPC stream.

Важно: история сообщений не хранится. Подписчик получает только новые события.

### Удаление сессии

1. Клиент вызывает `DeleteSession`.
2. Сервис останавливает Telegram-клиент и удаляет сессию из менеджера.

## gRPC API

Сервис описан в [api/proto/telegram/v1/service.proto].

Доступные методы:
- `CreateSession`
- `DeleteSession`
- `SendMessage`
- `SubscribeMessages`

## Требования

- Go `1.26`
- `protoc`
- `protoc-gen-go`
- `protoc-gen-go-grpc`
- Telegram API credentials:
  - `TG_APP_ID`
  - `TG_APP_HASH`

## Получение TG_APP_ID и TG_APP_HASH

1. Откройте `https://my.telegram.org`
2. Авторизуйтесь по номеру телефона.
3. Перейдите в `API development tools`.
4. Создайте приложение.
5. Возьмите:
   - `api_id` -> `TG_APP_ID`
   - `api_hash` -> `TG_APP_HASH`

## Локальный запуск

### 1. Установить переменные окружения

```bash
export TG_APP_ID=123456
export TG_APP_HASH=your_app_hash
export GRPC_ADDR=:50051
```

### 2. Сгенерировать protobuf-код

```bash
make proto
```

### 3. Запустить сервер

```bash
go run ./cmd/server
```

## Запуск в Docker

Перед запуском нужно экспортировать переменные окружения в shell.

```bash
export TG_APP_ID=123456
export TG_APP_HASH=your_app_hash
docker compose up --build
```

По умолчанию сервис доступен на `localhost:50051`.

Если нужно изменить внешний порт:

```bash
export TG_APP_ID=123456
export TG_APP_HASH=your_app_hash
export GRPC_PORT=50052
docker compose up --build
```

## Генерация protobuf-кода

В проекте есть `Makefile` с целью:

```bash
make proto
```

Генерация использует:
- `api/proto` как `import-path`;
- `gen` как директорию вывода.

## Примеры вызова через grpcurl


### CreateSession

```bash
grpcurl -plaintext \
  -import-path api/proto \
  -proto telegram/v1/service.proto \
  -d '{}' \
  localhost:50051 telegram.v1.TelegramService/CreateSession
```

Пример ответа:

```json
{
  "sessionId": "a1b2c3d4",
  "qrCode": "tg://login?token=..."
}
```

### SendMessage

```bash
grpcurl -plaintext \
  -import-path api/proto \
  -proto telegram/v1/service.proto \
  -d '{
    "session_id": "a1b2c3d4",
    "peer": "@durov",
    "text": "hello"
  }' \
  localhost:50051 telegram.v1.TelegramService/SendMessage
```

### SubscribeMessages

```bash
grpcurl -plaintext \
  -import-path api/proto \
  -proto telegram/v1/service.proto \
  -d '{
    "session_id": "a1b2c3d4"
  }' \
  localhost:50051 telegram.v1.TelegramService/SubscribeMessages
```

### DeleteSession

```bash
grpcurl -plaintext \
  -import-path api/proto \
  -proto telegram/v1/service.proto \
  -d '{
    "session_id": "a1b2c3d4"
  }' \
  localhost:50051 telegram.v1.TelegramService/DeleteSession
```

## Переменные окружения

- `TG_APP_ID`
  Идентификатор Telegram application.

- `TG_APP_HASH`
  Секрет Telegram application.

- `GRPC_ADDR`
  Адрес, на котором слушает gRPC-сервер. По умолчанию `:50051`.

- `GRPC_PORT`
  Внешний порт для `docker compose`. По умолчанию `50051`.

## Тесты

Запуск unit-тестов:

```bash
go test ./...
```
