package connection

import (
	"context"
	"errors"
	"testing"
)

func TestNewManagerValidation(t *testing.T) {
	if _, err := NewManager(ManagerConfig{}); err == nil {
		t.Fatal("NewManager() error = nil, want error for empty config")
	}

	if _, err := NewManager(ManagerConfig{AppID: 1}); err == nil {
		t.Fatal("NewManager() error = nil, want error for empty app hash")
	}

	manager, err := NewManager(ManagerConfig{
		AppID:   1,
		AppHash: "hash",
	})
	if err != nil {
		t.Fatalf("NewManager() error = %v", err)
	}
	if manager == nil {
		t.Fatal("NewManager() returned nil manager")
	}
}

func TestManagerCreateSessionClosed(t *testing.T) {
	manager := &Manager{
		cfg:    ManagerConfig{AppID: 1, AppHash: "hash"},
		store:  newMemoryStore(),
		closed: true,
	}

	if _, err := manager.CreateSession(context.Background(), CreateSessionParams{}); !errors.Is(err, ErrManagerClosed) {
		t.Fatalf("CreateSession() error = %v, want %v", err, ErrManagerClosed)
	}
}

func TestManagerSendMessageClosed(t *testing.T) {
	manager := &Manager{
		cfg:    ManagerConfig{AppID: 1, AppHash: "hash"},
		store:  newMemoryStore(),
		closed: true,
	}

	if _, err := manager.SendMessage(context.Background(), SessionID("session-1"), "@durov", "hello"); !errors.Is(err, ErrManagerClosed) {
		t.Fatalf("SendMessage() error = %v, want %v", err, ErrManagerClosed)
	}
}

func TestManagerCloseRemovesConnections(t *testing.T) {
	manager := &Manager{
		cfg:   ManagerConfig{AppID: 1, AppHash: "hash"},
		store: newMemoryStore(),
	}

	conn := newManagedConnection(ID("session-1"))
	if err := manager.store.Add(conn); err != nil {
		t.Fatalf("store.Add() error = %v", err)
	}

	if err := manager.Close(context.Background(), DeleteOptions{}); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if !manager.closed {
		t.Fatal("manager.closed = false, want true")
	}

	list, err := manager.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("List() len = %d, want 0", len(list))
	}
}
