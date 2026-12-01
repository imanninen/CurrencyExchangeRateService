package internal

import (
	"CurrencyExchangeRateService/internal/config"
	"CurrencyExchangeRateService/internal/service"
	"CurrencyExchangeRateService/internal/storage"
	"CurrencyExchangeRateService/internal/transport/httpgen"
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var pairPattern = regexp.MustCompile(`^[A-Z]{3,4}/[A-Z]{3,4}$`)

var _ httpgen.StrictServerInterface = CurrencyExchangeRateService{}

type CurrencyExchangeRateService struct {
	externalService *service.ExternalUpdater
	rateStorage     *storage.CurrencyExchangeRateStorage
	updateStorage   *storage.CurrencyExchangeRateUpdateStorage
}

func NewCurrencyExchangeRateService(cnf *config.ExternalAPIConfig) CurrencyExchangeRateService {
	return CurrencyExchangeRateService{service.NewExternalUpdater(cnf), storage.NewCurrencyExchangeRateStorage(), storage.NewCurrencyExchangeRateUpdateStorage()}
}

func (service CurrencyExchangeRateService) CreateRateUpdate(ctx context.Context, request httpgen.CreateRateUpdateRequestObject) (httpgen.CreateRateUpdateResponseObject, error) {
	if request.Body == nil {
		return httpgen.CreateRateUpdate400JSONResponse{
			Code:    "INVALID_REQUEST",
			Message: "request body is required",
		}, nil
	}

	base, target, ok := parseCurrencyPair(request.Body.Pair)
	if !ok {
		return httpgen.CreateRateUpdate400JSONResponse{
			Code:    "INVALID_CURRENCY_PAIR",
			Message: "pair must match format BASE/TARGET with 3-4 uppercase letters (e.g. EUR/MXN, EUR/USDT)",
		}, nil
	}

	newUUID, err := uuid.NewV7()
	if err != nil {
		return httpgen.CreateRateUpdate500JSONResponse{
			Code:    "INTERNAL_ERROR",
			Message: "failed to generate update identifier",
		}, nil
	}

	// todo: should be schedule update and return uuid
	res, err := service.externalService.UpdateExchangeRates(ctx, base, []string{target})
	if err != nil {
		return httpgen.CreateRateUpdate500JSONResponse{
			Code:    "EXTERNAL_API_ERROR",
			Message: err.Error(),
		}, nil
	}

	rateValue, exists := res.Rates[target]
	if !exists {
		return httpgen.CreateRateUpdate400JSONResponse{
			Code:    "UNSUPPORTED_CURRENCY_PAIR",
			Message: "exchange rate not available for requested currency pair",
		}, nil
	}

	updatedAt := res.UpdatedAt.UTC()
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}

	err = service.rateStorage.AddRateEntry(storage.CurrencyExchangeRate{
		BaseCurrency:   base,
		TargetCurrency: target,
		Rate:           rateValue,
		Time:           updatedAt,
		UpdateID:       newUUID,
	})
	if err != nil {
		return httpgen.CreateRateUpdate500JSONResponse{
			Code:    "INTERNAL_ERROR",
			Message: "failed to store exchange rate",
		}, nil
	}

	update := storage.RateUpdate{
		BaseCurrency:   base,
		TargetCurrency: target,
		Status:         string(httpgen.Completed),
		UpdateTime:     updatedAt,
	}
	err = service.updateStorage.AddRateUpdate(update, newUUID)
	if err != nil {
		return httpgen.CreateRateUpdate500JSONResponse{
			Code:    "INTERNAL_ERROR",
			Message: "failed to store rate update",
		}, nil
	}

	location := "/api/v1/rate-updates/" + newUUID.String()
	response := httpgen.CreateRateUpdate202JSONResponse{
		Body: httpgen.CreateRateUpdateResponse{
			UpdateId: newUUID,
		},
		Headers: httpgen.CreateRateUpdate202ResponseHeaders{
			Location: &location,
		},
	}

	return response, nil
}

func (service CurrencyExchangeRateService) GetRateUpdateByID(ctx context.Context, request httpgen.GetRateUpdateByIDRequestObject) (httpgen.GetRateUpdateByIDResponseObject, error) {
	loc, err := resolveTimezone(request.Params.XTimezone)
	if err != nil {
		return httpgen.GetRateUpdateByID400JSONResponse{
			Code:    "INVALID_TIMEZONE",
			Message: "unsupported X-Timezone header (expected IANA name like Europe/Berlin)",
		}, nil
	}

	rateUpdate, err := service.updateStorage.GetRateUpdateByID(request.UpdateId)
	if err != nil {
		return httpgen.GetRateUpdateByID500JSONResponse{
			Code:    "INTERNAL_ERROR",
			Message: "failed to load rate update",
		}, nil
	}
	if rateUpdate == nil {
		return httpgen.GetRateUpdateByID404JSONResponse{
			Code:    "UPDATE_NOT_FOUND",
			Message: "rate update not found",
		}, nil
	}

	pair := rateUpdate.BaseCurrency + "/" + rateUpdate.TargetCurrency

	switch httpgen.RateUpdateStatus(rateUpdate.Status) {
	case httpgen.Pending:
		return httpgen.GetRateUpdateByID202JSONResponse{
			UpdateId: request.UpdateId,
			Pair:     pair,
			Status:   httpgen.Pending,
		}, nil
	case httpgen.Failed:
		errMsg := rateUpdate.Error
		if errMsg == "" {
			errMsg = "background rate update failed"
		}
		return httpgen.GetRateUpdateByID422JSONResponse{
			UpdateId: request.UpdateId,
			Pair:     pair,
			Status:   httpgen.Failed,
			Error:    errMsg,
		}, nil
	case httpgen.Completed:
		rate := service.rateStorage.GetRateEntry(request.UpdateId)
		if rate == nil {
			return httpgen.GetRateUpdateByID500JSONResponse{
				Code:    "INTERNAL_ERROR",
				Message: "exchange rate entry not found for completed update",
			}, nil
		}
		updateTime := rateUpdate.UpdateTime
		if updateTime.IsZero() {
			updateTime = rate.Time
		}
		return httpgen.GetRateUpdateByID200JSONResponse{
			UpdateId:  request.UpdateId,
			Pair:      pair,
			Status:    httpgen.Completed,
			Rate:      rate.Rate,
			UpdatedAt: updateTime.In(loc),
		}, nil
	default:
		return httpgen.GetRateUpdateByID500JSONResponse{
			Code:    "INTERNAL_ERROR",
			Message: "unknown rate update status",
		}, nil
	}
}

func parseCurrencyPair(pair string) (string, string, bool) {
	if !pairPattern.MatchString(pair) {
		return "", "", false
	}
	return strings.Cut(pair, "/")
}

func resolveTimezone(tz *httpgen.TimezoneHeader) (*time.Location, error) {
	if tz == nil {
		return time.UTC, nil
	}

	name := strings.TrimSpace(*tz)
	if name == "" {
		return time.UTC, nil
	}

	if strings.EqualFold(name, "Local") {
		return nil, errors.New("invalid timezone: Local is not allowed")
	}

	return time.LoadLocation(name)
}

func (service CurrencyExchangeRateService) GetLatestRate(ctx context.Context, request httpgen.GetLatestRateRequestObject) (httpgen.GetLatestRateResponseObject, error) {
	base, target, ok := parseCurrencyPair(request.Params.Pair)
	if !ok {
		return httpgen.GetLatestRate400JSONResponse{
			Code:    "INVALID_CURRENCY_PAIR",
			Message: "pair must match format BASE/TARGET with 3-4 uppercase letters (e.g. EUR/MXN, EUR/USDT)",
		}, nil
	}

	loc, err := resolveTimezone(request.Params.XTimezone)
	if err != nil {
		return httpgen.GetLatestRate400JSONResponse{
			Code:    "INVALID_TIMEZONE",
			Message: "unsupported X-Timezone header (expected IANA name like Europe/Berlin)",
		}, nil
	}

	latest := service.rateStorage.GetLatestRateEntry(base, target)
	if latest == nil {
		return httpgen.GetLatestRate404JSONResponse{
			Code:    "QUOTE_NOT_FOUND",
			Message: "no quote found for the requested currency pair",
		}, nil
	}

	return httpgen.GetLatestRate200JSONResponse{
		Pair:      request.Params.Pair,
		Rate:      latest.Rate,
		UpdatedAt: latest.Time.In(loc),
	}, nil
}
