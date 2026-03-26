package connection

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/telegram/message"
	"github.com/gotd/td/tg"
)

// managedConnection инкапсулирует одну живую Telegram-сессию
// и все технические ресурсы, связанные с ней.
type managedConnection struct {
	mu sync.RWMutex

	sessionID ID
	user      *User

	client      *telegram.Client
	done        chan error
	initialized chan initResult
	stopCh      chan struct{}
	stopOnce    sync.Once

	subscribers map[chan IncomingMessage]struct{}
}

// initResult передает результат первичной инициализации сессии:
// QR-код для входа либо ошибку запуска.
type initResult struct {
	qrCode string
	err    error
}

// runtimeConfig содержит параметры, с которыми создается Telegram-клиент.
type runtimeConfig struct {
	appID          int
	appHash        string
	sessionStorage session.Storage
}

// newManagedConnection создает новую внутреннюю сессию.
func newManagedConnection(sessionID ID) *managedConnection {
	return &managedConnection{
		sessionID:   sessionID,
		done:        make(chan error, 1),
		initialized: make(chan initResult, 1),
		stopCh:      make(chan struct{}),
		subscribers: make(map[chan IncomingMessage]struct{}),
	}
}

// sessionIDValue возвращает идентификатор сессии.
func (c *managedConnection) sessionIDValue() ID {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sessionID
}

// snapshot формирует публичное состояние сессии.
func (c *managedConnection) snapshot() Snapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return Snapshot{
		ID:   c.sessionID,
		User: cloneUser(c.user),
	}
}

// start запускает инициализацию Telegram-сессии и ждет первого результата.
func (c *managedConnection) start(waitCtx context.Context, cfg runtimeConfig) (string, error) {
	c.mu.Lock()
	if c.client != nil {
		c.mu.Unlock()
		return "", fmt.Errorf("connection %s already started", c.sessionID)
	}

	dispatcher := tg.NewUpdateDispatcher()
	loggedIn := qrlogin.OnLoginToken(dispatcher)

	// Входящие сообщения сразу рассылаются активным подписчикам,
	// без хранения истории в памяти.
	dispatcher.OnNewMessage(func(ctx context.Context, entities tg.Entities, u *tg.UpdateNewMessage) error {
		msg, ok := u.Message.(*tg.Message)
		if !ok || msg.Out || msg.Message == "" {
			return nil
		}

		c.publish(IncomingMessage{
			SessionID: c.sessionID,
			MessageID: int64(msg.ID),
			From:      strconv.FormatInt(extractSenderID(msg.FromID), 10),
			Text:      msg.Message,
			Timestamp: int64(msg.Date),
		})
		return nil
	})

	c.client = telegram.NewClient(cfg.appID, cfg.appHash, telegram.Options{
		SessionStorage: cfg.sessionStorage,
		UpdateHandler:  dispatcher,
	})
	c.mu.Unlock()

	go c.run(loggedIn)

	select {
	case result := <-c.initialized:
		return result.qrCode, result.err
	case <-waitCtx.Done():
		c.requestStop()
		return "", waitCtx.Err()
	}
}

// run выполняет основной жизненный цикл Telegram-сессии.
func (c *managedConnection) run(loggedIn qrlogin.LoggedIn) {
	var initOnce sync.Once
	signalInitialized := func(result initResult) {
		initOnce.Do(func() {
			c.initialized <- result
			close(c.initialized)
		})
	}

	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go func() {
		select {
		case <-c.stopCh:
			cancel()
		case <-runCtx.Done():
		}
	}()

	err := c.client.Run(runCtx, func(ctx context.Context) error {
		status, err := c.client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("get auth status: %w", err)
		}

		if status.Authorized && status.User != nil {
			c.setAuthorized(convertUser(status.User))
			signalInitialized(initResult{})
			<-ctx.Done()
			return nil
		}

		qr := c.client.QR()
		_, err = qr.Auth(ctx, loggedIn, func(ctx context.Context, token qrlogin.Token) error {
			// QR-код нужен только на этапе создания сессии,
			// поэтому он передается через initResult и не сохраняется в состоянии.
			signalInitialized(initResult{qrCode: token.URL()})
			return nil
		})
		if err != nil {
			return fmt.Errorf("qr auth: %w", err)
		}

		self, err := c.client.Self(ctx)
		if err != nil {
			return fmt.Errorf("get self: %w", err)
		}

		c.setAuthorized(convertUser(self))
		signalInitialized(initResult{})

		<-ctx.Done()
		return nil
	})

	if err != nil {
		signalInitialized(initResult{err: err})
	}

	c.closeSubscribers()
	c.done <- err
	close(c.done)
}

// sendMessage отправляет текстовое сообщение через текущую сессию.
func (c *managedConnection) sendMessage(ctx context.Context, peer, text string) (SendMessageResult, error) {
	c.mu.RLock()
	client := c.client
	user := c.user
	c.mu.RUnlock()

	if client == nil {
		return SendMessageResult{}, ErrConnectionNotFound
	}
	if user == nil {
		return SendMessageResult{}, ErrConnectionNotAuthorized
	}

	updates, err := message.NewSender(client.API()).Resolve(peer).Text(ctx, text)
	if err != nil {
		return SendMessageResult{}, fmt.Errorf("send text: %w", err)
	}

	messageID, err := extractSentMessageID(updates)
	if err != nil {
		return SendMessageResult{}, err
	}

	return SendMessageResult{MessageID: messageID}, nil
}

// subscribeMessages подписывает вызывающего на новые входящие сообщения.
func (c *managedConnection) subscribeMessages(ctx context.Context, buffer int) (<-chan IncomingMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.client == nil {
		return nil, ErrConnectionNotFound
	}

	if buffer <= 0 {
		buffer = 1
	}

	ch := make(chan IncomingMessage, buffer)
	c.subscribers[ch] = struct{}{}

	go func() {
		<-ctx.Done()
		c.removeSubscriber(ch)
	}()

	return ch, nil
}

// stop завершает работу сессии и при необходимости выполняет logout.
func (c *managedConnection) stop(ctx context.Context, opts DeleteOptions) error {
	c.mu.RLock()
	client := c.client
	user := c.user
	c.mu.RUnlock()

	if client == nil {
		return nil
	}

	var result error
	if opts.Logout && user != nil {
		if _, err := client.API().AuthLogOut(ctx); err != nil && !errors.Is(err, context.Canceled) {
			result = fmt.Errorf("logout: %w", err)
		}
	}

	c.requestStop()

	select {
	case err := <-c.done:
		if err != nil && !errors.Is(err, context.Canceled) && result == nil {
			result = err
		}
	case <-ctx.Done():
		if result == nil {
			result = ctx.Err()
		}
	}

	return result
}

// requestStop инициирует остановку сессии только один раз.
func (c *managedConnection) requestStop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
	})
}

// publish рассылает новое сообщение всем текущим подписчикам.
func (c *managedConnection) publish(msg IncomingMessage) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	for ch := range c.subscribers {
		select {
		case ch <- msg:
		default:
		}
	}
}

// removeSubscriber удаляет подписчика и закрывает его канал.
func (c *managedConnection) removeSubscriber(ch chan IncomingMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.subscribers[ch]; ok {
		delete(c.subscribers, ch)
		close(ch)
	}
}

// closeSubscribers закрывает все активные подписки на сообщения.
func (c *managedConnection) closeSubscribers() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for ch := range c.subscribers {
		delete(c.subscribers, ch)
		close(ch)
	}
}

// setAuthorized сохраняет данные авторизованного пользователя.
func (c *managedConnection) setAuthorized(user *User) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.user = cloneUser(user)
}

// convertUser преобразует тип пользователя gotd в доменную модель.
func convertUser(user *tg.User) *User {
	if user == nil {
		return nil
	}

	return &User{
		ID:        user.ID,
		Username:  user.Username,
		FirstName: user.FirstName,
		LastName:  user.LastName,
	}
}

// extractSenderID извлекает числовой идентификатор отправителя из Telegram peer.
func extractSenderID(from tg.PeerClass) int64 {
	switch v := from.(type) {
	case *tg.PeerUser:
		return v.UserID
	case *tg.PeerChannel:
		return v.ChannelID
	case *tg.PeerChat:
		return int64(v.ChatID)
	default:
		return 0
	}
}

// newID генерирует идентификатор новой сессии.
func newID() (ID, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return ID(hex.EncodeToString(buf[:])), nil
}

// extractSentMessageID достает идентификатор отправленного сообщения
// из разных вариантов ответа Telegram API.
func extractSentMessageID(updates tg.UpdatesClass) (int64, error) {
	switch u := updates.(type) {
	case *tg.UpdateShortSentMessage:
		return int64(u.ID), nil
	case *tg.Updates:
		return extractMessageIDFromUpdateList(u.Updates)
	case *tg.UpdatesCombined:
		return extractMessageIDFromUpdateList(u.Updates)
	default:
		return 0, fmt.Errorf("unexpected send response type %T", updates)
	}
}

// extractMessageIDFromUpdateList ищет message_id в списке update-событий.
func extractMessageIDFromUpdateList(updates []tg.UpdateClass) (int64, error) {
	for _, upd := range updates {
		switch v := upd.(type) {
		case *tg.UpdateMessageID:
			return int64(v.ID), nil
		case *tg.UpdateNewMessage:
			msg, ok := v.Message.(*tg.Message)
			if ok {
				return int64(msg.ID), nil
			}
		}
	}

	return 0, fmt.Errorf("sent message id not found in updates")
}
