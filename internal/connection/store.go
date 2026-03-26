package connection

import "sync"

// memoryStore - простое in-memory хранилище активных сессий.
//
// Потокобезопасно хранит текущий набор managedConnection.
type memoryStore struct {
	mu    sync.RWMutex
	conns map[ID]*managedConnection
}

// newMemoryStore создает пустое in-memory хранилище сессий.
func newMemoryStore() *memoryStore {
	return &memoryStore{
		conns: make(map[ID]*managedConnection),
	}
}

// Add добавляет новую сессию в хранилище.
func (s *memoryStore) Add(conn *managedConnection) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.conns[conn.sessionIDValue()]; exists {
		return ErrConnectionAlreadyExists
	}

	s.conns[conn.sessionIDValue()] = conn
	return nil
}

// Get возвращает сессию по ее идентификатору.
func (s *memoryStore) Get(sessionID ID) (*managedConnection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	conn, ok := s.conns[sessionID]
	if !ok {
		return nil, ErrConnectionNotFound
	}

	return conn, nil
}

// Delete удаляет сессию из хранилища и возвращает ее.
func (s *memoryStore) Delete(sessionID ID) (*managedConnection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	conn, ok := s.conns[sessionID]
	if !ok {
		return nil, ErrConnectionNotFound
	}

	delete(s.conns, sessionID)
	return conn, nil
}

// List возвращает список всех активных сессий.
func (s *memoryStore) List() []*managedConnection {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]*managedConnection, 0, len(s.conns))
	for _, conn := range s.conns {
		out = append(out, conn)
	}

	return out
}
