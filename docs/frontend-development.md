# Frontend: разработка и локальный запуск

Документ описывает текущую реализацию frontend NoisePlace. Команды ниже выполняются из корня репозитория, если не указано иное.

## Технологии и требования

Frontend построен на Vue 3, TypeScript, Vite, Vue Router и Pinia. HTTP-запросы выполняются через Fetch API в общем клиенте `src/services/http.ts`. Зависимости устанавливаются npm.

Требования:
- Node.js **22.18.0 или новее в линейке 22** либо **24.12.0 и новее** (см. `engines` в `frontend/package.json`).
- npm, поставляемый с Node.js.
- Git.
- Для запуска всего проекта в контейнерах — Docker Engine и Docker Compose v2.

Проверка версий:

```bash
node --version
npm --version
docker compose version
```

## Установка и запуск frontend отдельно

1. Клонируйте репозиторий и перейдите в каталог frontend:

```bash
git clone https://github.com/Paramirqa/NoisePlace.git
cd NoisePlace/frontend
```

2. Установите зависимости:

```bash
npm ci
```

3. При необходимости создайте `.env.local` в каталоге `frontend` и укажите адрес API:

```dotenv
VITE_API_URL=http://localhost:8080/api/v1
```

Если переменная не задана, клиент использует `http://localhost:8080/api/v1`. Backend должен быть запущен и доступен по этому адресу. Для локальной разработки Vite также проксирует запросы `/api` на `http://localhost:8080` по умолчанию; целевой адрес можно переопределить переменной `VITE_PROXY_TARGET`.

4. Запустите dev-сервер:

```bash
npm run dev
```

Frontend будет доступен по адресу http://localhost:5173.

## Запуск всего проекта через Docker Compose

Команды выполняются из корня репозитория.

1. Создайте локальный файл `.env` и задайте обязательные значения:

```dotenv
POSTGRES_PASSWORD=your-local-database-password
JWT_SECRET=your-random-secret-at-least-32-characters
```

При необходимости в этом же файле можно переопределить `POSTGRES_DB`, `POSTGRES_USER`, `VITE_API_URL` и `VITE_PROXY_TARGET`. По умолчанию Compose использует `music_platform`, `music`, `/api/v1` и `http://app:8080` соответственно. Не добавляйте локальный `.env` в Git и не используйте приведённые демонстрационные значения как реальные секреты.

2. Соберите образы и запустите сервисы:

```bash
docker compose up --build
```

3. Адреса локальных сервисов:
- Frontend: http://localhost:5173
- Backend API: http://localhost:8080
- Backend health check: http://localhost:8080/healthz
- Backend readiness check: http://localhost:8080/readyz

В Compose браузер отправляет API-запросы на относительный путь `/api/v1`. Vite проксирует их на backend service `app:8080` внутри Docker-сети. Поэтому имя `app` не требуется и не должно использоваться в URL браузера.

Основные переменные корневого `.env`:

| Переменная | Назначение | Значение по умолчанию |
|---|---|---|
| `POSTGRES_DB` | Имя базы PostgreSQL | `music_platform` |
| `POSTGRES_USER` | Пользователь PostgreSQL | `music` |
| `POSTGRES_PASSWORD` | Пароль PostgreSQL; обязателен | Нет |
| `JWT_SECRET` | Секрет подписи JWT; обязателен | Нет |
| `VITE_API_URL` | Базовый URL API для frontend | `/api/v1` |
| `VITE_PROXY_TARGET` | Адрес backend для Vite proxy внутри Compose | `http://app:8080` |

Чтобы остановить контейнеры:

```bash
docker compose down
```

Чтобы остановить контейнеры и удалить также данные PostgreSQL:

```bash
docker compose down -v
```

Команда с `-v` удаляет volume базы данных и приводит к потере локальных данных. Для пересборки frontend после изменения Dockerfile или зависимостей:

```bash
docker compose build frontend
docker compose up -d frontend
```

Для просмотра логов:

```bash
docker compose logs -f frontend
docker compose logs -f app
```

## Production-сборка

Из каталога `frontend`:

```bash
npm run type-check
npm run build
npm run preview
```

Команда `npm run build` выполняет проверку типов и production-сборку Vite. Результат находится в `frontend/dist`. `npm run preview` запускает локальный сервер для просмотра собранного приложения; это не production web server.

## Структура frontend

```text
frontend/
├── public/                 # Статические файлы
├── src/
│   ├── assets/             # Изображения и другие ресурсы
│   ├── components/         # Переиспользуемые UI-компоненты
│   ├── router/             # Маршруты и navigation guards
│   ├── services/           # HTTP-клиент и интеграция с API
│   ├── stores/             # Глобальное состояние Pinia
│   ├── styles/             # Глобальные стили
│   ├── types/              # Общие TypeScript-типы
│   ├── views/              # Страничные Vue-компоненты
│   ├── App.vue             # Корневой компонент
│   └── main.ts             # Точка входа
├── tests/                  # Node.js tests
├── index.html
├── package.json
├── package-lock.json
└── vite.config.ts
```

### Маршрутизация

Маршруты объявлены в `src/router/index.ts`. Основные публичные страницы: главная, каталог исполнителей и релизов, страницы деталей исполнителя и релиза, поиск, вход и регистрация. Профиль и библиотека помечены `requiresAuth`; маршрутизатор перенаправляет неавторизованного пользователя на страницу входа. Для страниц входа и регистрации используется `guestOnly`.

### Состояние и авторизация

Глобальное состояние авторизации хранится в Pinia store `src/stores/auth.ts`. Access token сохраняется в `sessionStorage` под ключом `access_token`; состояние пользователя загружается через `GET /users/me`. При logout токен и пользовательское состояние очищаются. Не храните токены или другие секреты в исходном коде и переменных, доступных публичному frontend, кроме предусмотренного клиентского access token.

### API-клиент и ошибки

Общий клиент находится в `src/services/http.ts`. Используйте `request<T>()`, а не создавайте несогласованные fetch-вызовы для новых API-интеграций. Клиент:
- добавляет `Content-Type: application/json` для запросов с body, если заголовок не задан;
- по запросу добавляет `Authorization: Bearer <token>`;
- обрабатывает пустой ответ `204`;
- преобразует сетевые и HTTP-ошибки в `ApiError` со статусом;
- использует `VITE_API_URL` как базовый URL.

Не помещайте приватные серверные секреты в переменные с префиксом `VITE_`: такие значения встраиваются в клиентский bundle.

## Проверки и качество кода

Доступные npm scripts (из `frontend`):

| Команда | Назначение |
|---|---|
| `npm run dev` | Vite dev-сервер |
| `npm run type-check` | Проверка TypeScript и Vue типов |
| `npm test` | Запуск тестов |
| `npm run test:watch` | Тесты в watch-режиме |
| `npm run build` | Проверка типов и production-сборка |
| `npm run build-only` | Только production-сборка Vite |
| `npm run preview` | Просмотр production-сборки |

Отдельные npm scripts для lint и форматирования в текущем `package.json` не настроены. Не указывайте их как обязательные проверки, пока соответствующие инструменты и scripts не добавлены.

Тесты используют встроенный Node.js test runner и файлы `frontend/tests/*.test.mjs`. Сейчас покрыты общий HTTP-клиент и компиляционная проверка компонента `UiButton`. Запросы изолируются подменой `fetch`; тесты не требуют работающего backend. Подробности и рекомендации по добавлению тестов: [frontend/tests/README.md](../frontend/tests/README.md).

Перед Pull Request выполните:

```bash
npm ci
npm run type-check
npm test
npm run build
```

Новые компоненты и страницы именуйте по назначению; переиспользуемые элементы размещайте в `src/components`, страницы — в `src/views`, API-логику — в `src/services`, глобальное состояние — в `src/stores`. Для новой логики добавляйте тесты и не коммитьте `node_modules`, `dist`, локальные env-файлы или секреты.

## Интеграция с backend

- OpenAPI спецификация: [docs/openapi.yaml](./openapi.yaml).
- Локальный backend API: `http://localhost:8080/api/v1`.
- Health/readiness endpoints: `/healthz` и `/readyz` (вне префикса `/api/v1`).
- Авторизация: access token, полученный от `POST /api/v1/auth/login`, передаётся в заголовке `Authorization: Bearer <access_token>` для защищённых endpoint.
- Публичные endpoint каталога доступны без токена; защищённые endpoint должны вызываться с авторизацией согласно OpenAPI.

При изменении API сначала согласуйте контракт с backend-разработчиком и обновите OpenAPI спецификацию. Затем синхронно обновите TypeScript-типы, методы API и обработку ошибок на frontend. Не выводите структуру ответа или коды ошибок из предположений: источником контракта является OpenAPI и фактическая реализация backend.

## Git и Pull Request

- Создавайте отдельную ветку от актуальной `main` для задачи; используйте понятный префикс, например `feat/`, `fix/`, `docs/` или `test/`.
- Используйте короткие commit messages в принятом стиле, например `feat(frontend): add release filters` или `docs(frontend): clarify local setup`.
- В PR укажите связанную Issue, кратко опишите изменения и перечислите выполненные проверки.
- Не отмечайте проверки как успешные, если они не запускались.
- Перед отправкой убедитесь, что в diff нет случайных файлов окружения, секретов, артефактов сборки и локальных зависимостей.

## Полезные ссылки

- [Репозиторий NoisePlace](https://github.com/Paramirqa/NoisePlace)
- [Frontend README](../frontend/README.md)
- [OpenAPI](./openapi.yaml)
- [Frontend tests guide](../frontend/tests/README.md)
- [Issue #45 — документация frontend](https://github.com/Paramirqa/NoisePlace/issues/45)
