package connection

import "testing"

func TestSnapshotHelpers(t *testing.T) {
	s := Snapshot{
		ID:     ID("session-1"),
		QRCode: "tg://login?token=123",
	}

	if got := s.SessionID(); got != "session-1" {
		t.Fatalf("SessionID() = %q, want %q", got, "session-1")
	}
	if got := s.QRCodeValue(); got != "tg://login?token=123" {
		t.Fatalf("QRCodeValue() = %q, want %q", got, "tg://login?token=123")
	}
}

func TestCloneUser(t *testing.T) {
	original := &User{
		ID:        42,
		Username:  "tester",
		FirstName: "Test",
		LastName:  "User",
	}

	cloned := cloneUser(original)
	if cloned == nil {
		t.Fatal("cloneUser() returned nil")
	}
	if cloned == original {
		t.Fatal("cloneUser() returned the same pointer")
	}

	cloned.Username = "changed"
	if original.Username != "tester" {
		t.Fatalf("original user was mutated, got %q", original.Username)
	}

	if cloneUser(nil) != nil {
		t.Fatal("cloneUser(nil) must return nil")
	}
}
