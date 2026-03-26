package grpcserver

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	telegramv1 "telegram-service/gen/telegram/v1"
	"telegram-service/internal/connection"
)

// Server реализует gRPC API поверх connection.Manager.
type Server struct {
	telegramv1.UnimplementedTelegramServiceServer

	manager *connection.Manager
}

// New создает gRPC-сервер для работы с Telegram-сессиями.
func New(manager *connection.Manager) *Server {
	return &Server{manager: manager}
}

// CreateSession создает новую Telegram-сессию.
func (s *Server) CreateSession(
	ctx context.Context,
	_ *telegramv1.CreateSessionRequest,
) (*telegramv1.CreateSessionResponse, error) {
	snapshot, err := s.manager.CreateSession(ctx, connection.CreateSessionParams{})
	if err != nil {
		return nil, toStatusError(err)
	}

	return &telegramv1.CreateSessionResponse{
		SessionId: snapshot.SessionID(),
		QrCode:    snapshot.QRCodeValue(),
	}, nil
}

// DeleteSession удаляет существующую Telegram-сессию.
func (s *Server) DeleteSession(
	ctx context.Context,
	req *telegramv1.DeleteSessionRequest,
) (*telegramv1.DeleteSessionResponse, error) {
	sessionID := strings.TrimSpace(req.GetSessionId())
	if sessionID == "" {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}

	if err := s.manager.DeleteSession(ctx, connection.SessionID(sessionID), connection.DeleteSessionOptions{}); err != nil {
		return nil, toStatusError(err)
	}

	return &telegramv1.DeleteSessionResponse{}, nil
}

// SendMessage отправляет текстовое сообщение через указанную сессию.
func (s *Server) SendMessage(
	ctx context.Context,
	req *telegramv1.SendMessageRequest,
) (*telegramv1.SendMessageResponse, error) {
	sessionID := strings.TrimSpace(req.GetSessionId())
	peer := strings.TrimSpace(req.GetPeer())
	if sessionID == "" {
		return nil, status.Error(codes.InvalidArgument, "session_id is required")
	}
	if peer == "" {
		return nil, status.Error(codes.InvalidArgument, "peer is required")
	}
	if req.GetText() == "" {
		return nil, status.Error(codes.InvalidArgument, "text is required")
	}

	result, err := s.manager.SendMessage(ctx, connection.SessionID(sessionID), peer, req.GetText())
	if err != nil {
		return nil, toStatusError(err)
	}

	return &telegramv1.SendMessageResponse{
		MessageId: result.MessageID,
	}, nil
}

// SubscribeMessages открывает поток новых входящих сообщений для указанной сессии.
func (s *Server) SubscribeMessages(
	req *telegramv1.SubscribeMessagesRequest,
	stream telegramv1.TelegramService_SubscribeMessagesServer,
) error {
	sessionID := strings.TrimSpace(req.GetSessionId())
	if sessionID == "" {
		return status.Error(codes.InvalidArgument, "session_id is required")
	}

	msgCh, err := s.manager.SubscribeMessages(stream.Context(), connection.SessionID(sessionID), 32)
	if err != nil {
		return toStatusError(err)
	}

	for {
		select {
		case <-stream.Context().Done():
			return nil
		case msg, ok := <-msgCh:
			if !ok {
				return nil
			}
			if err := stream.Send(&telegramv1.MessageUpdate{
				MessageId: msg.MessageID,
				From:      msg.From,
				Text:      msg.Text,
				Timestamp: msg.Timestamp,
			}); err != nil {
				return err
			}
		}
	}
}

func toStatusError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, connection.ErrConnectionNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, connection.ErrConnectionAlreadyExists):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, connection.ErrConnectionNotAuthorized):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, connection.ErrManagerClosed):
		return status.Error(codes.Unavailable, err.Error())
	default:
		return status.Error(codes.Internal, err.Error())
	}
}
