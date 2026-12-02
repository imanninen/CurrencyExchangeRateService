package service

import (
	"CurrencyExchangeRateService/internal/config"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type ExternalUpdater struct {
	externalAPIKey string
	baseURL        string
	httpClient     *http.Client
}

type ExchangeRatesResult struct {
	Base      string
	UpdatedAt time.Time
	Rates     map[string]float64
}

type externalRateResponse struct {
	Meta struct {
		Code       int    `json:"code"`
		Disclaimer string `json:"disclaimer"`
	} `json:"meta"`
	Response struct {
		Date  time.Time          `json:"date"`
		Base  string             `json:"base"`
		Rates map[string]float64 `json:"rates"`
	} `json:"response"`
}

func NewExternalUpdater(externalConfig *config.ExternalAPIConfig) *ExternalUpdater {
	return &ExternalUpdater{
		externalAPIKey: externalConfig.ExternalAPIKey,
		baseURL:        externalConfig.BaseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (e *ExternalUpdater) UpdateExchangeRates(ctx context.Context, baseCurrency string, targetCurrencies []string) (*ExchangeRatesResult, error) {
	if len(targetCurrencies) == 0 {
		return nil, errors.New("at least one target currency is required")
	}

	parsedURL, err := e.getURL(baseCurrency)
	if err != nil {
		return nil, fmt.Errorf("get url: %w", err)
	}
	e.constructQuery(parsedURL, baseCurrency, targetCurrencies)

	req, err := createExternalRequest(ctx, parsedURL)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	resp, err := e.httpClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return nil, fmt.Errorf("external exchange rate request failed: %w", urlErr.Err)
		}
		return nil, errors.New("external exchange rate request failed")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("unexpected status %d from rate provider", resp.StatusCode)
	}

	var payload externalRateResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode rate provider response: %w", err)
	}

	if payload.Meta.Code != http.StatusOK {
		return nil, fmt.Errorf("unexpected meta code %d from rate provider", payload.Meta.Code)
	}

	return &ExchangeRatesResult{
		Base:      payload.Response.Base,
		UpdatedAt: payload.Response.Date.UTC(),
		Rates:     payload.Response.Rates,
	}, nil
}

func (e *ExternalUpdater) getURL(baseCurrency string) (*url.URL, error) {
	if baseCurrency == "" {
		return nil, errors.New("baseCurrency is required")
	}

	endpoint, err := url.JoinPath(e.baseURL, "latest")
	if err != nil {
		return nil, fmt.Errorf("join endpoint path: %w", err)
	}

	parsedURL, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("parse endpoint url: %w", err)
	}
	return parsedURL, nil
}

func (e *ExternalUpdater) constructQuery(parsedURL *url.URL, baseCurrency string, targetCurrencies []string) {
	query := parsedURL.Query()
	query.Set("api_key", e.externalAPIKey)
	query.Set("base", baseCurrency)
	query.Set("symbols", strings.Join(targetCurrencies, ","))
	parsedURL.RawQuery = query.Encode()
}

func createExternalRequest(ctx context.Context, parsedURL *url.URL) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	return req, nil
}
