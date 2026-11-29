package storage

type CurrencyExchangeRate struct {
	Currency string
	Rate     float64
}

type CurrencyExchangeRateStorage struct {
}

func NewCurrencyExchangeRateStorage() *CurrencyExchangeRateStorage {}

func (s *CurrencyExchangeRateStorage) GetRate(currency string) (float64, error) {}

func (s *CurrencyExchangeRateStorage) UpdateRate(currency string) (float64, error) {}

func (s *CurrencyExchangeRateStorage) DeleteRate(currency string) (float64, error) {}

type CurrencyExchangeRateUpdateStorage struct {
}
