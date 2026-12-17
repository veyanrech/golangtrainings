package projects

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

type projectItem struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type Storage interface {
	Add(p projectItem) (projectItem, error)
	GetAll() []projectItem
	GetLen() int
	GetPage(cursor, limit int) []projectItem
	GetById(id string) (projectItem, bool)
	GetByName(name string) (projectItem, bool)
	Delete(id string) bool
}

type StorageImpl struct {
	data   []projectItem
	byId   map[string]projectItem
	byName map[string]projectItem
	mux    sync.Mutex
}

func NewStorage() Storage {
	return &StorageImpl{
		data:   make([]projectItem, 0),
		byId:   make(map[string]projectItem),
		byName: make(map[string]projectItem),
		mux:    sync.Mutex{},
	}
}
func (s *StorageImpl) Add(p projectItem) (projectItem, error) {
	s.mux.Lock()
	defer s.mux.Unlock()

	if existing, ok := s.byName[p.Name]; ok {
		return existing, nil
	}

	p.CreatedAt = time.Now()
	p.ID = uuid.NewString()
	s.data = append(s.data, p)
	s.byId[p.ID] = p
	s.byName[p.Name] = p
	return p, nil
}

func (s *StorageImpl) GetAll() []projectItem {
	s.mux.Lock()
	defer s.mux.Unlock()
	return s.data
}

func (s *StorageImpl) GetLen() int {
	s.mux.Lock()
	defer s.mux.Unlock()
	return len(s.data)
}

func (s *StorageImpl) GetPage(cursor, limit int) []projectItem {
	s.mux.Lock()
	defer s.mux.Unlock()

	if cursor < 0 {
		cursor = 0
	}
	if cursor >= len(s.data) {
		cursor = len(s.data)
	}
	if limit <= 0 {
		return []projectItem{}
	}

	end := cursor + limit
	if end > len(s.data) {
		end = len(s.data)
	}
	return s.data[cursor:end]
}

func (s *StorageImpl) GetById(id string) (projectItem, bool) {
	s.mux.Lock()
	defer s.mux.Unlock()
	p, ok := s.byId[id]
	return p, ok
}

func (s *StorageImpl) GetByName(name string) (projectItem, bool) {
	s.mux.Lock()
	defer s.mux.Unlock()
	p, ok := s.byName[name]
	return p, ok
}

func (s *StorageImpl) Delete(id string) bool {
	s.mux.Lock()
	defer s.mux.Unlock()
	p, ok := s.byId[id]
	if !ok {
		return false
	}
	delete(s.byId, id)
	delete(s.byName, p.Name)
	for i, item := range s.data {
		if item.ID == id {
			s.data = append(s.data[:i], s.data[i+1:]...)
			break
		}
	}
	return true
}
