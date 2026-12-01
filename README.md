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
