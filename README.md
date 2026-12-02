# CurrencyExchangeRateService

I started with architecture template. I split all work for independent parts: working skeleton of the service(some basic http server to test the api and containerization), business logic implementation (external service implementation) and database implementation

### How to run?
1. Register at https://currencybeacon.com/api-documentation#base-url and get API key there. (use it in `2.`)
2. Create `.env` file in `deployment` folder. Use `.env.example` as a template to fill all env variables.
3. To start the server execute this at project root (don't forget to create .env file in `deployment` folder):
```sh
docker compose -f deployment/docker-compose.yaml up --build
```

`deployment/.env` is ignored by Git and excluded from the Docker build context. The compose file has no fallback values: every variable from `deployment/.env.example` is required, and `docker compose` stops if one is missing or empty.

## API Specification (`api/exchangeAPI.yaml`)

The contract is defined in **OpenAPI 3.1.0** (`api/exchangeAPI.yaml`) with `servers` omitted intentionally

### Endpoints

| Method | Path | Operation ID | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/rate-updates` | `createRateUpdate` | Enqueues a background quote update for a currency pair (body `{"pair":"EUR/MXN"}`) and returns `202 Accepted` with `update_id` and a `Location` header. Returns `429` when the request limit is exceeded and no stored rate is available. |
| `GET` | `/api/v1/rate-updates/{update_id}` | `getRateUpdateByID` | Returns the update by ID: `200` with `status`, `rate`, and `updated_at` once completed, `202` while pending, `422` if the update failed, `404` for an unknown ID. |
| `GET` | `/api/v1/rates/latest?pair=EUR/MXN` | `getLatestRate` | Returns the latest known `rate` and `updated_at` for the pair (stored, inverted, or derived through USD), or `404` if none is available. |

Currency pairs use 3–4 letter uppercase codes (`^[A-Z]{3,4}/[A-Z]{3,4}$`, e.g. `EUR/USDT`). Both `GET` endpoints accept an optional `X-Timezone` header with an IANA timezone name (e.g. `Europe/Berlin`); `updated_at` is converted to it, and defaults to UTC.

I used tool to generate http boilerplate code from `exchangeAPI.yaml` with command:
`go tool oapi-codegen -config api/oapi-codegen.yaml api/exchangeAPI.yaml`

I chose https://currencybeacon.com/api-documentation#base-url to get the currency exchange rates. In free plan it has 5000 requests per month. 
5000 requests per month is 166 requests per day and ~6 requests per hour. So we want to bound the number of requests per hour to 6.

The best aproach for requests limiting is to use sliding window rate limiter. But in our case we are limiting number of requests not because our server will be overloaded, but because we want to limit the number of requests to the external API. So I think we will be fine with basic tracking number of requests per hour.

I'm using `uuid.NewV7()` as an id for rate update since it is unique and it is good for DB primary key because it is using the time under the hood
## Database

Rate updates are stored in PostgreSQL in the `rate_updates` table. The schema is initialized from `deployment/postgres/init/001_create_rate_updates.sql` when the database volume is first created. It stores the UUID, status, nullable rate and update timestamp, and base/target currency codes. The latest-rate query considers completed updates only.

Besides the primary key on `id` (used by `GET /api/v1/rate-updates/{update_id}` and by workers updating a row), the table has one extra index:

```sql
CREATE INDEX IF NOT EXISTS rate_updates_latest_completed_idx
    ON rate_updates (base_currency, target_currency, updated_at DESC)
    WHERE status = 'completed';
```

It serves the latest-rate lookup, which runs for `GET /api/v1/rates/latest` and for requests over the limit, including inverse and USD cross-rate lookups. It is a partial index: only `completed` rows are indexed, so `pending` and `failed` rows don't make it bigger.

PostgreSQL is published on host port `5433` (set by `POSTGRES_PORT`), because `5432` is often taken by a local PostgreSQL. Inside Compose the service still connects to `postgres:5432`; only connections from your machine use `localhost:5433`.

PostgreSQL data persists in the `pgdata` named volume; the initialization script only runs for a new volume. To recreate the database and rerun initialization, use `docker compose -f deployment/docker-compose.yaml down -v`

When running the Go service directly on your machine, provide a PostgreSQL URL, for example:

```sh
DATABASE_URL='postgres://exchange_user:local_dev_password@localhost:5433/exchange_db?sslmode=disable' go run ./cmd
```

## Background updates

- `POST /api/v1/rate-updates` stores a `pending` row and queues a job on an in-process worker pool. A worker calls CurrencyBeacon and sets the row to `completed` (rate and provider timestamp) or `failed`; poll `GET /api/v1/rate-updates/{update_id}` for the result.
- Every hour (and once at startup) the service stores `USD/EUR` and `USD/MXN`.
- At most 5 user requests per hour reach the provider. Requests over the limit (or when the queue is full) get an already `completed` update with the latest stored rate. If there is none, the response is `429`.
- Stored rates are reused for other pairs: an inverted pair uses `1/rate` (`EUR/USD = 1 / USD/EUR`), and other pairs are derived through USD (`EUR/MXN = USD/MXN / USD/EUR`, timestamped with the older of the two). `GET /api/v1/rates/latest` uses the same lookup.

The worker count (`4`), queue size (`100`), request limit (`5` per hour), and scheduled refresh interval (`1h`) are currently hardcoded in `internal/server.go`.

The queue is in memory: jobs still queued when the process crashes stay `pending`.

## Logging

The service uses Go's standard `log/slog` logger with text output. Set `LOG_LEVEL` to `debug`, `info`, `warn`, or `error`; if unset or invalid, it defaults to `info`.

## Future improvements

For periodic (bulk) updates we can https://github.com/fawazahmed0/exchange-api api, since it provides whole list of rates in a single request so that we can avoid hardcoding the list of targets.
