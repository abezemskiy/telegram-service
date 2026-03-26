package connection

import (
	"errors"
	"testing"
)

func TestMemoryStoreAddGetDeleteList(t *testing.T) {
	store := newMemoryStore()
	conn := newManagedConnection(ID("session-1"))

	if err := store.Add(conn); err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	got, err := store.Get(ID("session-1"))
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if got != conn {
		t.Fatal("Get() returned unexpected connection")
	}

	list := store.List()
	if len(list) != 1 {
		t.Fatalf("List() len = %d, want 1", len(list))
	}
	if list[0] != conn {
		t.Fatal("List() returned unexpected connection")
	}

	deleted, err := store.Delete(ID("session-1"))
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if deleted != conn {
		t.Fatal("Delete() returned unexpected connection")
	}

	if _, err := store.Get(ID("session-1")); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("Get() after delete error = %v, want %v", err, ErrConnectionNotFound)
	}
}

func TestMemoryStoreAddDuplicate(t *testing.T) {
	store := newMemoryStore()
	conn := newManagedConnection(ID("session-1"))

	if err := store.Add(conn); err != nil {
		t.Fatalf("first Add() error = %v", err)
	}
	if err := store.Add(conn); !errors.Is(err, ErrConnectionAlreadyExists) {
		t.Fatalf("second Add() error = %v, want %v", err, ErrConnectionAlreadyExists)
	}
}
