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
