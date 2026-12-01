package storage

import (
	"container/list"
	"sync"
	"time"

	"github.com/google/uuid"
)

type CurrencyExchangeRate struct {
	BaseCurrency   string
	TargetCurrency string
	Rate           float64
	Time           time.Time
	UpdateID       uuid.UUID
}

type RateUpdate struct {
	BaseCurrency   string
	TargetCurrency string
	Status         string
	UpdateTime     time.Time
	Error          string
}

type CurrencyExchangeRateStorage struct {
	lock    sync.Mutex
	storage list.List
}
type CurrencyExchangeRateUpdateStorage struct {
	lock    sync.Mutex
	storage map[uuid.UUID]RateUpdate
}

func NewCurrencyExchangeRateStorage() *CurrencyExchangeRateStorage {
	return &CurrencyExchangeRateStorage{}
}

func NewCurrencyExchangeRateUpdateStorage() *CurrencyExchangeRateUpdateStorage {
	return &CurrencyExchangeRateUpdateStorage{storage: make(map[uuid.UUID]RateUpdate)}
}

func (s *CurrencyExchangeRateUpdateStorage) AddRateUpdate(entry RateUpdate, id uuid.UUID) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.storage[id] = entry
	return nil
}

func (s *CurrencyExchangeRateUpdateStorage) GetRateUpdateByID(id uuid.UUID) (*RateUpdate, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	entry, ok := s.storage[id]
	if !ok {
		return nil, nil
	}
	return &entry, nil
}

func (s *CurrencyExchangeRateStorage) AddRateEntry(entry CurrencyExchangeRate) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.storage.PushBack(entry)
	return nil
}

func (s *CurrencyExchangeRateStorage) GetRateEntry(updateID uuid.UUID) *CurrencyExchangeRate {
	s.lock.Lock()
	defer s.lock.Unlock()

	for e := s.storage.Front(); e != nil; e = e.Next() {
		entry := e.Value.(CurrencyExchangeRate)
		if entry.UpdateID == updateID {
			return &entry
		}
	}
	return nil
}

func (s *CurrencyExchangeRateStorage) GetLatestRateEntry(baseCurrency, targetCurrency string) *CurrencyExchangeRate {
	s.lock.Lock()
	defer s.lock.Unlock()

	var latest *CurrencyExchangeRate
	for e := s.storage.Back(); e != nil; e = e.Prev() {
		entry := e.Value.(CurrencyExchangeRate)
		if entry.BaseCurrency == baseCurrency && entry.TargetCurrency == targetCurrency {
			if latest == nil || entry.Time.After(latest.Time) {
				candidate := entry
				latest = &candidate
			}
		}
	}
	return latest
}
