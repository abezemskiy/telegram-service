package connection

import (
	"errors"
)

// ID - внутренний идентификатор сущности в пакете connection.
type ID string

// SessionID - идентификатор Telegram-сессии.
type SessionID = ID

var (
	// ErrConnectionNotFound возвращается, если сессия не найдена.
	ErrConnectionNotFound = errors.New("connection not found")
	// ErrConnectionAlreadyExists возвращается, если сессия с таким идентификатором уже существует.
	ErrConnectionAlreadyExists = errors.New("connection already exists")
	// ErrConnectionNotAuthorized возвращается, если операция требует авторизованную сессию.
	ErrConnectionNotAuthorized = errors.New("connection is not authorized")
	// ErrManagerClosed возвращается, если менеджер уже закрыт и не принимает новые операции.
	ErrManagerClosed = errors.New("connection manager is closed")
)

// User описывает авторизованного пользователя Telegram.
type User struct {
	ID        int64
	Username  string
	FirstName string
	LastName  string
}

// Snapshot - публичное состояние Telegram-сессии.
//
// В нем хранятся только данные, которые удобно отдавать наружу,
// без внутренних деталей реализации.
type Snapshot struct {
	ID     ID
	QRCode string
	User   *User
}

// SessionID возвращает идентификатор сессии в строковом виде.
func (s Snapshot) SessionID() string {
	return string(s.ID)
}

// QRCodeValue возвращает QR-код для авторизации, если он был получен при создании сессии.
func (s Snapshot) QRCodeValue() string {
	return s.QRCode
}

// IncomingMessage - нормализованное входящее сообщение Telegram.
type IncomingMessage struct {
	SessionID ID
	MessageID int64
	From      string
	Text      string
	Timestamp int64
}

// CreateParams описывает параметры создания сессии.
type CreateParams struct {
	ID ID
}

// CreateSessionParams - алиас параметров создания сессии.
type CreateSessionParams = CreateParams

// DeleteOptions описывает параметры удаления сессии.
type DeleteOptions struct {
	Logout bool
}

// DeleteSessionOptions - алиас параметров удаления сессии.
type DeleteSessionOptions = DeleteOptions

// SendMessageResult содержит результат отправки сообщения.
type SendMessageResult struct {
	MessageID int64
}

// cloneUser создает копию пользователя, чтобы внешние слои не могли
// изменить внутреннее состояние сессии через разделяемый указатель.
func cloneUser(user *User) *User {
	if user == nil {
		return nil
	}
	cpy := *user
	return &cpy
}
