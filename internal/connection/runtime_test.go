package connection

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

func TestManagedConnectionSnapshotReturnsCopy(t *testing.T) {
	conn := newManagedConnection(ID("session-1"))
	conn.setAuthorized(&User{
		ID:        100,
		Username:  "tester",
		FirstName: "Test",
		LastName:  "User",
	})

	snapshot := conn.snapshot()
	if snapshot.User == nil {
		t.Fatal("snapshot.User is nil")
	}

	snapshot.User.Username = "changed"

	current := conn.snapshot()
	if current.User.Username != "tester" {
		t.Fatalf("internal state was mutated, got %q", current.User.Username)
	}
}

func TestManagedConnectionSubscribeMessagesWithoutClient(t *testing.T) {
	conn := newManagedConnection(ID("session-1"))

	if _, err := conn.subscribeMessages(context.Background(), 1); !errors.Is(err, ErrConnectionNotFound) {
		t.Fatalf("subscribeMessages() error = %v, want %v", err, ErrConnectionNotFound)
	}
}

func TestManagedConnectionPublishToSubscriber(t *testing.T) {
	conn := newManagedConnection(ID("session-1"))
	conn.client = &telegram.Client{}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	msgCh, err := conn.subscribeMessages(ctx, 1)
	if err != nil {
		t.Fatalf("subscribeMessages() error = %v", err)
	}

	want := IncomingMessage{
		SessionID: ID("session-1"),
		MessageID: 10,
		From:      "42",
		Text:      "hello",
		Timestamp: 123,
	}
	conn.publish(want)

	select {
	case got := <-msgCh:
		if got != want {
			t.Fatalf("message = %#v, want %#v", got, want)
		}
	case <-time.After(time.Second):
		t.Fatal("did not receive published message")
	}
}

func TestManagedConnectionSubscribeCancelClosesChannel(t *testing.T) {
	conn := newManagedConnection(ID("session-1"))
	conn.client = &telegram.Client{}

	ctx, cancel := context.WithCancel(context.Background())
	msgCh, err := conn.subscribeMessages(ctx, 1)
	if err != nil {
		t.Fatalf("subscribeMessages() error = %v", err)
	}

	cancel()

	select {
	case _, ok := <-msgCh:
		if ok {
			t.Fatal("channel must be closed after cancel")
		}
	case <-time.After(time.Second):
		t.Fatal("subscription channel was not closed")
	}
}

func TestManagedConnectionRequestStopIdempotent(t *testing.T) {
	conn := newManagedConnection(ID("session-1"))

	conn.requestStop()
	conn.requestStop()
}

func TestExtractSenderID(t *testing.T) {
	tests := []struct {
		name string
		peer tg.PeerClass
		want int64
	}{
		{name: "user", peer: &tg.PeerUser{UserID: 10}, want: 10},
		{name: "channel", peer: &tg.PeerChannel{ChannelID: 20}, want: 20},
		{name: "chat", peer: &tg.PeerChat{ChatID: 30}, want: 30},
		{name: "unknown", peer: nil, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractSenderID(tt.peer); got != tt.want {
				t.Fatalf("extractSenderID() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestExtractSentMessageID(t *testing.T) {
	short := &tg.UpdateShortSentMessage{ID: 100}
	if got, err := extractSentMessageID(short); err != nil || got != 100 {
		t.Fatalf("extractSentMessageID(short) = (%d, %v), want (100, nil)", got, err)
	}

	updates := &tg.Updates{
		Updates: []tg.UpdateClass{
			&tg.UpdateMessageID{ID: 200},
		},
	}
	if got, err := extractSentMessageID(updates); err != nil || got != 200 {
		t.Fatalf("extractSentMessageID(updates) = (%d, %v), want (200, nil)", got, err)
	}

	updatesCombined := &tg.UpdatesCombined{
		Updates: []tg.UpdateClass{
			&tg.UpdateNewMessage{
				Message: &tg.Message{ID: 300},
			},
		},
	}
	if got, err := extractSentMessageID(updatesCombined); err != nil || got != 300 {
		t.Fatalf("extractSentMessageID(updatesCombined) = (%d, %v), want (300, nil)", got, err)
	}
}

func TestExtractSentMessageIDNotFound(t *testing.T) {
	updates := &tg.Updates{}
	if _, err := extractSentMessageID(updates); err == nil {
		t.Fatal("extractSentMessageID() error = nil, want non-nil")
	}
}
