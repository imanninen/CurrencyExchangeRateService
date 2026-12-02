package internal

import (
	"CurrencyExchangeRateService/internal/service"
	"CurrencyExchangeRateService/internal/storage"
	"CurrencyExchangeRateService/internal/transport/httpgen"
	"context"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

var pairPattern = regexp.MustCompile(`^[A-Z]{3,4}/[A-Z]{3,4}$`)

type CurrencyExchangeRateService struct {
	updateStorage storage.RateUpdateStorage
	updates       *service.RateUpdateService
}

func NewCurrencyExchangeRateService(updateStorage storage.RateUpdateStorage, scheduler service.UpdateScheduler, limiter *rate.Limiter) CurrencyExchangeRateService {
	return CurrencyExchangeRateService{
		updateStorage: updateStorage,
		updates:       service.NewRateUpdateService(updateStorage, scheduler, limiter),
	}
}

func (s CurrencyExchangeRateService) CreateRateUpdate(ctx context.Context, request httpgen.CreateRateUpdateRequestObject) (httpgen.CreateRateUpdateResponseObject, error) {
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

	updateID, err := s.updates.RequestUpdate(ctx, base, target)
	if errors.Is(err, service.ErrNoStoredRate) {
		return tooManyRequests(), nil
	}
	if err != nil {
		slog.Error("failed to request rate update", "error", err, "pair", request.Body.Pair)
		return internalCreateError("failed to schedule exchange rate update"), nil
	}

	slog.Info("rate update requested", "update_id", updateID, "pair", request.Body.Pair)
	return acceptedResponse(updateID), nil
}

func (s CurrencyExchangeRateService) GetRateUpdateByID(ctx context.Context, request httpgen.GetRateUpdateByIDRequestObject) (httpgen.GetRateUpdateByIDResponseObject, error) {
	loc, err := resolveTimezone(request.Params.XTimezone)
	if err != nil {
		return httpgen.GetRateUpdateByID400JSONResponse{
			Code:    "INVALID_TIMEZONE",
			Message: "unsupported X-Timezone header (expected IANA name like Europe/Berlin)",
		}, nil
	}

	rateUpdate, err := s.updateStorage.GetRateUpdateByID(ctx, request.UpdateId)
	if err != nil {
		slog.Error("failed to load rate update", "error", err, "update_id", request.UpdateId)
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
		return httpgen.GetRateUpdateByID422JSONResponse{
			UpdateId: request.UpdateId,
			Pair:     pair,
			Status:   httpgen.Failed,
			Error:    "background rate update failed",
		}, nil
	case httpgen.Completed:
		if rateUpdate.Rate == nil || rateUpdate.UpdatedAt == nil {
			slog.Error("completed rate update is missing its rate or timestamp", "update_id", request.UpdateId)
			return httpgen.GetRateUpdateByID500JSONResponse{
				Code:    "INTERNAL_ERROR",
				Message: "completed rate update is missing its rate or timestamp",
			}, nil
		}
		return httpgen.GetRateUpdateByID200JSONResponse{
			UpdateId:  request.UpdateId,
			Pair:      pair,
			Status:    httpgen.Completed,
			Rate:      *rateUpdate.Rate,
			UpdatedAt: rateUpdate.UpdatedAt.In(loc),
		}, nil
	default:
		slog.Error("unknown rate update status", "update_id", request.UpdateId, "status", rateUpdate.Status)
		return httpgen.GetRateUpdateByID500JSONResponse{
			Code:    "INTERNAL_ERROR",
			Message: "unknown rate update status",
		}, nil
	}
}

func (s CurrencyExchangeRateService) GetLatestRate(ctx context.Context, request httpgen.GetLatestRateRequestObject) (httpgen.GetLatestRateResponseObject, error) {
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

	latest, err := service.ResolveRate(ctx, s.updateStorage, base, target)
	if err != nil {
		slog.Error("failed to load latest exchange rate", "error", err, "pair", request.Params.Pair)
		return httpgen.GetLatestRate500JSONResponse{
			Code:    "INTERNAL_ERROR",
			Message: "failed to load latest exchange rate",
		}, nil
	}
	if latest == nil {
		slog.Warn("latest exchange rate not available", "pair", request.Params.Pair)
		return httpgen.GetLatestRate404JSONResponse{
			Code:    "QUOTE_NOT_FOUND",
			Message: "no quote found for the requested currency pair",
		}, nil
	}

	return httpgen.GetLatestRate200JSONResponse{
		Pair:      request.Params.Pair,
		Rate:      *latest.Rate,
		UpdatedAt: latest.UpdatedAt.In(loc),
	}, nil
}

func acceptedResponse(id uuid.UUID) httpgen.CreateRateUpdate202JSONResponse {
	location := "/api/v1/rate-updates/" + id.String()
	return httpgen.CreateRateUpdate202JSONResponse{
		Body: httpgen.CreateRateUpdateResponse{
			UpdateId: id,
		},
		Headers: httpgen.CreateRateUpdate202ResponseHeaders{
			Location: &location,
		},
	}
}

func tooManyRequests() httpgen.CreateRateUpdate429JSONResponse {
	return httpgen.CreateRateUpdate429JSONResponse{
		Code:    "RATE_LIMIT_EXCEEDED",
		Message: "too many update requests and no stored quote is available for this currency pair; try again later",
	}
}

func internalCreateError(message string) httpgen.CreateRateUpdate500JSONResponse {
	return httpgen.CreateRateUpdate500JSONResponse{
		Code:    "INTERNAL_ERROR",
		Message: message,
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

var _ httpgen.StrictServerInterface = CurrencyExchangeRateService{}
