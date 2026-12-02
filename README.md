I started with architecture template. I split all work for independent parts: working skeleton of the service(some basic http server to test the api and containerization), business logic implementation (service implementation) and database implementation

# CurrencyExchangeRateService

Asynchronous microservice for updating and retrieving currency exchange rate quotes (e.g., `EUR/MXN`).

## API Specification (`api/exchangeAPI.yaml`)

The contract is defined in **OpenAPI 3.1.0** (`api/exchangeAPI.yaml`) with `servers` omitted intentionally

### Endpoints

| Method | Path | Operation ID | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/rate-updates` | `createRateUpdate` | Enqueues a background quote update for a currency pair and returns `202 Accepted` with `update_id`. |
| `GET` | `/api/v1/rate-updates/{update_id}` | `getRateUpdateByID` | Returns the update status (`pending`, `completed`, `failed`), updated `rate`, and `updated_at` timestamp. |

Generate code with command:
`go tool oapi-codegen -config api/oapi-codegen.yaml api/exchangeAPI.yaml`

I chose https://currencybeacon.com/api-documentation#base-url to get the currency exchange rates. In free plan it has 5000 requests per month. 
5000 requests per month is 166 requests per day and ~6 requests per hour. So we want to bound the number of requests per hour to 6.
The best aproach for requests limiting is to use sliding window rate limiter. But in our case we are limiting number of requests not because our server will be overloaded, but because we want to limit the number of requests to the external API. So I think we will be fine with basic tracking number of requests per hour

I'm using `uuid.NewV7()` as an id for rate update since it is unique and it is good for DB primary key because it is using the time under the hood

To Run `docker compose -f deployment/docker-compose.yaml up --build`

## Database

Rate updates are stored in PostgreSQL in the `rate_updates` table. The schema is initialized from `deployment/postgres/init/001_create_rate_updates.sql` when the database volume is first created. It stores the UUID, status, nullable rate and update timestamp, and base/target currency codes. The latest-rate query considers completed updates only.

Start the service and PostgreSQL from the project root:

```sh
docker compose -f deployment/docker-compose.yaml up --build
```

Docker Compose reads container settings from `deployment/.env`, not from the root `.env` (the root one is for `go run ./cmd`). Create it from the example and set your CurrencyBeacon key to enable live quote updates:

```sh
cp deployment/.env.example deployment/.env
```

`deployment/.env` is ignored by Git and excluded from the Docker build context. The compose file has no fallback values: every variable from `deployment/.env.example` is required, and `docker compose` stops if one is missing or empty.

PostgreSQL is published on host port `5433` (set by `POSTGRES_PORT`), because `5432` is often taken by a local PostgreSQL. Inside Compose the service still connects to `postgres:5432`; only connections from your machine use `localhost:5433`.

PostgreSQL data persists in the `pgdata` named volume; the initialization script only runs for a new volume. To recreate the database and rerun initialization, use `docker compose -f deployment/docker-compose.yaml down -v` (this deletes the stored database data).

When running the Go service directly on your machine, provide a PostgreSQL URL, for example:

```sh
DATABASE_URL='postgres://exchange_user:local_dev_password@localhost:5433/exchange_db?sslmode=disable' go run ./cmd
```

Set `TEST_DATABASE_URL` to a disposable PostgreSQL database URL to run the storage integration test; without it, that test is skipped:

```sh
TEST_DATABASE_URL='postgres://exchange_user:local_dev_password@localhost:5433/exchange_db?sslmode=disable' go test ./internal/storage -run TestPostgresRateUpdateStorage
```

## Logging

The service uses Go's standard `log/slog` logger with text output. Set `LOG_LEVEL` to `debug`, `info`, `warn`, or `error`; if unset or invalid, it defaults to `info`.
