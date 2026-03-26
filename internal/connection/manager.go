package connection

import (
	"context"
	"fmt"
	"sync"

	"github.com/gotd/td/session"
)

// ManagerConfig содержит общую конфигурацию для всех Telegram-сессий.
//
// AppID и AppHash - это credentials Telegram-приложения,
// при этом каждая сессия все равно живет независимо от остальных.
type ManagerConfig struct {
	AppID   int
	AppHash string
}

// Manager управляет набором независимых Telegram-сессий.
//
// Он отвечает за создание, поиск, перечисление и остановку сессий,
// а логика конкретной сессии находится в managedConnection.
type Manager struct {
	cfg   ManagerConfig
	store *memoryStore

	mu     sync.RWMutex
	closed bool
}

// NewManager - фабричная функция для создания нового менеджера Telegram-сессий.
func NewManager(cfg ManagerConfig) (*Manager, error) {
	if cfg.AppID == 0 {
		return nil, fmt.Errorf("app id is required")
	}
	if cfg.AppHash == "" {
		return nil, fmt.Errorf("app hash is required")
	}

	return &Manager{
		cfg:   cfg,
		store: newMemoryStore(),
	}, nil
}

// CreateSession создает новую Telegram-сессию и запускает ее инициализацию.
func (m *Manager) CreateSession(ctx context.Context, params CreateSessionParams) (Snapshot, error) {
	if err := m.checkOpen(); err != nil {
		return Snapshot{}, err
	}

	sessionID := params.ID
	if sessionID == "" {
		generatedSessionID, err := newID()
		if err != nil {
			return Snapshot{}, fmt.Errorf("generate session id: %w", err)
		}
		sessionID = generatedSessionID
	}

	conn := newManagedConnection(sessionID)
	if err := m.store.Add(conn); err != nil {
		return Snapshot{}, err
	}

	// Метод ждет только начальной инициализации сессии.
	// После этого сама сессия продолжает работать независимо,
	// пока ее явно не удалят или не будет закрыт менеджер.
	qrCode, err := conn.start(ctx, runtimeConfig{
		appID:          m.cfg.AppID,
		appHash:        m.cfg.AppHash,
		sessionStorage: &session.StorageMemory{},
	})
	if err != nil {
		_, _ = m.store.Delete(sessionID)
		return Snapshot{}, err
	}

	snapshot := conn.snapshot()
	snapshot.QRCode = qrCode
	return snapshot, nil
}

// Create - обертка над CreateSession.
func (m *Manager) Create(ctx context.Context, params CreateParams) (Snapshot, error) {
	return m.CreateSession(ctx, params)
}

// Get возвращает текущее публичное состояние сессии.
func (m *Manager) Get(sessionID ID) (Snapshot, error) {
	conn, err := m.store.Get(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	return conn.snapshot(), nil
}

// List возвращает список всех активных сессий.
func (m *Manager) List() ([]Snapshot, error) {
	conns := m.store.List()
	out := make([]Snapshot, 0, len(conns))
	for _, conn := range conns {
		out = append(out, conn.snapshot())
	}
	return out, nil
}

// SendMessage отправляет текстовое сообщение через указанную сессию.
func (m *Manager) SendMessage(ctx context.Context, sessionID SessionID, peer, text string) (SendMessageResult, error) {
	if err := m.checkOpen(); err != nil {
		return SendMessageResult{}, err
	}

	conn, err := m.store.Get(sessionID)
	if err != nil {
		return SendMessageResult{}, err
	}
	return conn.sendMessage(ctx, peer, text)
}

// SendText - обертка над SendMessage без результата отправки.
func (m *Manager) SendText(ctx context.Context, sessionID ID, to, text string) error {
	_, err := m.SendMessage(ctx, sessionID, to, text)
	return err
}

// SubscribeMessages подписывает вызывающего на новые входящие сообщения сессии.
func (m *Manager) SubscribeMessages(ctx context.Context, sessionID SessionID, buffer int) (<-chan IncomingMessage, error) {
	conn, err := m.store.Get(sessionID)
	if err != nil {
		return nil, err
	}
	return conn.subscribeMessages(ctx, buffer)
}

// DeleteSession останавливает и удаляет указанную сессию.
func (m *Manager) DeleteSession(ctx context.Context, sessionID SessionID, opts DeleteSessionOptions) error {
	conn, err := m.store.Delete(sessionID)
	if err != nil {
		return err
	}
	return conn.stop(ctx, opts)
}

// Delete - обертка над DeleteSession.
func (m *Manager) Delete(ctx context.Context, sessionID ID, opts DeleteOptions) error {
	return m.DeleteSession(ctx, sessionID, opts)
}

// Close корректно завершает работу менеджера и всех активных сессий.
func (m *Manager) Close(ctx context.Context, opts DeleteOptions) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	m.mu.Unlock()

	var firstErr error
	conns := m.store.List()
	for _, conn := range conns {
		if _, err := m.store.Delete(conn.sessionIDValue()); err != nil {
			continue
		}
		if err := conn.stop(ctx, opts); err != nil && firstErr == nil {
			firstErr = err
		}
	}

	return firstErr
}

// checkOpen проверяет, что менеджер еще принимает новые операции.
func (m *Manager) checkOpen() error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.closed {
		return ErrManagerClosed
	}
	return nil
}
