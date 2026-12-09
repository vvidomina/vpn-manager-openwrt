package ubus

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
)

// DefaultSocketPath — фактический путь сокета на проверенном устройстве
// (E1) и значение по умолчанию, закреплённое в ubus (CMake: UBUS_UNIX_SOCKET).
const DefaultSocketPath = "/var/run/ubus/ubus.sock"

// clientIDChannel — UBUS_CLIENT_ID_CHANNEL (ubusmsg.h): id 1 зарезервирован за
// channel-режимом, обычный клиент получает id > 1.
const clientIDChannel uint32 = 1

// Ошибки транспорта.
var (
	// ErrAlreadyRegistered — объект уже зарегистрирован на этом соединении.
	ErrAlreadyRegistered = errors.New("ubus: object already registered")
	// ErrRegistrationFailed — ubusd отклонил регистрацию или удаление объекта.
	ErrRegistrationFailed = errors.New("ubus: object registration failed")
	// ErrObjectNotFound — LOOKUP не вернул идентификатор объекта.
	ErrObjectNotFound = errors.New("ubus: object not found")
)

// Config — настройки ubus-сервера.
type Config struct {
	// SocketPath — путь к Unix-сокету ubusd.
	SocketPath string
	// Objects — регистрируемые объекты; по умолчанию Registry().
	Objects []Object
	// Authorizer — единственная точка проверки прав; по умолчанию DenyAuthorizer.
	Authorizer Authorizer
	// Logger — журнал демона; по умолчанию отключён.
	Logger logging.Logger
	// DialTimeout — таймаут подключения и чтения HELLO.
	DialTimeout time.Duration
	// RequestTimeout — таймаут одного исходящего запроса (регистрация,
	// удаление, LOOKUP/INVOKE для E3).
	RequestTimeout time.Duration
	// BackoffMin/BackoffMax — пауза переподключения.
	BackoffMin time.Duration
	BackoffMax time.Duration
	// ShutdownGrace — время ожидания активных обработчиков при остановке.
	ShutdownGrace time.Duration
	// HandlerConcurrency — предел одновременных обработчиков вызовов.
	HandlerConcurrency int
}

// Server — владелец соединения с ubusd и зарегистрированных объектов.
type Server struct {
	cfg        Config
	objects    []Object
	dispatcher *Dispatcher
	log        logging.Logger

	ready     chan struct{}
	readyOnce sync.Once

	connMu sync.Mutex
	cur    *conn
}

// NewServer проверяет реестр и заполняет значения по умолчанию.
func NewServer(cfg Config) (*Server, error) {
	if cfg.SocketPath == "" {
		cfg.SocketPath = DefaultSocketPath
	}
	if cfg.Objects == nil {
		cfg.Objects = Registry()
	}
	if cfg.Authorizer == nil {
		cfg.Authorizer = DenyAuthorizer{}
	}
	if cfg.Logger == nil {
		cfg.Logger = logging.New(io.Discard, logging.LevelError)
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = 2 * time.Second
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 5 * time.Second
	}
	if cfg.BackoffMin <= 0 {
		cfg.BackoffMin = time.Second
	}
	if cfg.BackoffMax < cfg.BackoffMin {
		cfg.BackoffMax = 30 * time.Second
	}
	if cfg.ShutdownGrace <= 0 {
		cfg.ShutdownGrace = 2 * time.Second
	}
	if cfg.HandlerConcurrency <= 0 {
		cfg.HandlerConcurrency = 32
	}
	if err := validateRegistry(cfg.Objects); err != nil {
		return nil, fmt.Errorf("ubus: %w", err)
	}
	return &Server{
		cfg:        cfg,
		objects:    cfg.Objects,
		dispatcher: newDispatcher(cfg.Authorizer, cfg.Logger),
		log:        cfg.Logger,
		ready:      make(chan struct{}),
	}, nil
}

// Ready закрывается после первой успешной регистрации всех объектов. Сигнал
// означает, что транспорт и реестр готовы, и не заменяет проверку прав.
func (s *Server) Ready() <-chan struct{} { return s.ready }

// Dispatcher возвращает точку обработки вызовов (для тестов и диагностики).
func (s *Server) Dispatcher() *Dispatcher { return s.dispatcher }

// SetAuthorizer заменяет реализацию проверки прав до или во время работы.
// nil возвращает безопасный режим DenyAuthorizer.
func (s *Server) SetAuthorizer(a Authorizer) { s.dispatcher.SetAuthorizer(a) }

// SetHandler registers the application handler used after a successful
// authorization. A nil handler keeps the safe unsupported response.
func (s *Server) SetHandler(h Handler) { s.dispatcher.SetHandler(h) }

// Caller реализует CallerProvider: отдаёт текущее соединение или nil, если
// соединения с ubusd нет. После переподключения возвращается новое соединение,
// поэтому закэшированный id объекта не используется.
func (s *Server) Caller() Caller {
	s.connMu.Lock()
	defer s.connMu.Unlock()
	if s.cur == nil {
		return nil
	}
	return s.cur
}

func (s *Server) setCaller(c *conn) {
	s.connMu.Lock()
	s.cur = c
	s.connMu.Unlock()
}

// Run подключается к ubusd и работает до отмены контекста. Потеря соединения
// не завершает процесс: выполняется переподключение с ростом паузы
// 1 с → 30 с. Бизнес-операции при переподключении не выполняются.
func (s *Server) Run(ctx context.Context) error {
	backoff := s.cfg.BackoffMin
	for {
		if ctx.Err() != nil {
			return nil
		}

		c, err := s.connect(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			s.log.Warn("подключение к ubusd не удалось",
				"socket", s.cfg.SocketPath, "error", err, "retry_in", backoff.String())
			if !sleepCtx(ctx, backoff) {
				return nil
			}
			backoff = nextBackoff(backoff, s.cfg.BackoffMax)
			continue
		}
		backoff = s.cfg.BackoffMin

		s.serve(ctx, c)
		if ctx.Err() != nil {
			return nil
		}
		s.log.Warn("соединение с ubusd потеряно, переподключение", "retry_in", backoff.String())
		if !sleepCtx(ctx, backoff) {
			return nil
		}
		backoff = nextBackoff(backoff, s.cfg.BackoffMax)
	}
}

func (s *Server) connect(ctx context.Context) (*conn, error) {
	dialer := net.Dialer{Timeout: s.cfg.DialTimeout}
	raw, err := dialer.DialContext(ctx, "unix", s.cfg.SocketPath)
	if err != nil {
		return nil, err
	}

	c := newConn(raw, s.cfg, s.dispatcher)

	// libubus читает HELLO синхронно до любого запроса (ubus_reconnect).
	_ = raw.SetReadDeadline(time.Now().Add(s.cfg.DialTimeout))
	hello, err := readMessage(raw)
	_ = raw.SetReadDeadline(time.Time{})
	if err != nil {
		_ = raw.Close()
		return nil, fmt.Errorf("hello: %w", err)
	}
	if hello.Type != MsgHello {
		_ = raw.Close()
		return nil, fmt.Errorf("hello: unexpected message type %d", hello.Type)
	}
	if hello.Peer <= clientIDChannel {
		_ = raw.Close()
		return nil, fmt.Errorf("hello: invalid client id %d", hello.Peer)
	}
	c.localID = hello.Peer
	s.log.Info("подключение к ubusd установлено",
		"socket", s.cfg.SocketPath, "client_id", c.localID)

	// README: регистрация выполняется запросами, ответы на которые принимает
	// цикл чтения. Он запускается до первого ADD_OBJECT, иначе ответы остаются
	// в сокете и запрос уходит в таймаут.
	c.startReader(ctx)

	if err := c.registerObjects(ctx, s.objects); err != nil {
		_ = c.Close()
		c.waitReader()
		return nil, err
	}
	s.log.Info("объекты зарегистрированы", "objects", len(s.objects))
	s.setCaller(c)
	s.readyOnce.Do(func() { close(s.ready) })
	return c, nil
}

// serve обслуживает одно соединение. При штатной отмене контекста объекты
// снимаются, активные обработчики получают ShutdownGrace, затем сокет
// закрывается.
func (s *Server) serve(ctx context.Context, c *conn) {
	// Пока соединение не восстановлено, авторизация обязана отказывать.
	defer s.setCaller(nil)

	stop := make(chan struct{})
	shutdownDone := make(chan struct{})

	go func() {
		defer close(shutdownDone)
		select {
		case <-ctx.Done():
			c.beginShutdown()
			c.removeObjects(context.Background(), 3*time.Second)
			c.waitHandlers(s.cfg.ShutdownGrace)
			_ = c.Close()
		case <-stop:
		}
	}()

	err := c.waitReader()
	close(stop)

	if ctx.Err() != nil {
		<-shutdownDone
		s.log.Info("ubus-транспорт остановлен")
		return
	}

	_ = c.Close()
	<-shutdownDone
	s.log.Warn("чтение из ubusd прервано", "error", err)
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func nextBackoff(cur, max time.Duration) time.Duration {
	next := cur * 2
	if next > max {
		return max
	}
	return next
}

// callKey — ключ ожидающего запроса: seq и peer, как в ubus_find_request.
type callKey struct {
	seq  uint16
	peer uint32
}

type callEvent struct {
	msg    *Message
	status *int32
}

type pendingCall struct {
	events chan callEvent
}

type registeredObject struct {
	name string
	id   uint32
}

// conn — одно соединение с ubusd.
type conn struct {
	nc   net.Conn
	cfg  Config
	disp *Dispatcher
	log  logging.Logger

	localID uint32
	seq     atomic.Uint32

	writeMu sync.Mutex

	mu         sync.Mutex
	pending    map[callKey]*pendingCall
	byID       map[uint32]Object
	objIDs     map[string]uint32
	registered []registeredObject

	sem       chan struct{}
	handlers  sync.WaitGroup
	closing   atomic.Bool
	closed    atomic.Bool
	readerErr chan error
}

func newConn(nc net.Conn, cfg Config, disp *Dispatcher) *conn {
	return &conn{
		nc:      nc,
		cfg:     cfg,
		disp:    disp,
		log:     cfg.Logger,
		pending: make(map[callKey]*pendingCall),
		byID:    make(map[uint32]Object),
		objIDs:  make(map[string]uint32),
		sem:     make(chan struct{}, cfg.HandlerConcurrency),
	}
}

// Close закрывает сокет; повторный вызов безопасен.
func (c *conn) Close() error {
	if c.closed.Swap(true) {
		return nil
	}
	return c.nc.Close()
}

func (c *conn) beginShutdown() { c.closing.Store(true) }

func (c *conn) objectByID(id uint32) (Object, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o, ok := c.byID[id]
	return o, ok
}

// registerObjects регистрирует объекты последовательно. Повторная регистрация
// того же объекта на этом соединении запрещена.
func (c *conn) registerObjects(ctx context.Context, objects []Object) error {
	for _, obj := range objects {
		if _, exists := c.idFor(obj.Name); exists {
			return fmt.Errorf("%w: %s", ErrAlreadyRegistered, obj.Name)
		}

		attrs := [][]byte{
			encodeBlobAttr(AttrObjPath, append([]byte(obj.Name), 0)),
			encodeBlobAttr(AttrSignature, obj.signature()),
		}
		msgs, status, err := c.request(ctx, MsgAddObject, 0, attrs...)
		if err != nil {
			return fmt.Errorf("register %s: %w", obj.Name, err)
		}
		if status != StatusOK {
			return fmt.Errorf("%w: %s: status %d", ErrRegistrationFailed, obj.Name, status)
		}

		var id, typeID uint32
		found := false
		for _, m := range msgs {
			if v, ok := messageAttrUint32(m, AttrObjID); ok {
				id = v
				found = true
				if t, ok := messageAttrUint32(m, AttrObjType); ok {
					typeID = t
				}
			}
		}
		if !found {
			return fmt.Errorf("%w: %s: no object id in reply", ErrRegistrationFailed, obj.Name)
		}

		c.mu.Lock()
		c.objIDs[obj.Name] = id
		c.byID[id] = obj
		c.registered = append(c.registered, registeredObject{name: obj.Name, id: id})
		c.mu.Unlock()

		c.log.Debug("объект зарегистрирован", "object", obj.Name, "obj_id", id, "type_id", typeID)
	}
	return nil
}

func (c *conn) idFor(name string) (uint32, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id, ok := c.objIDs[name]
	return id, ok
}

// removeObjects снимает зарегистрированные объекты в пределах общего бюджета.
// Ошибки не прерывают остановку: при потере соединения объекты уже исчезли из
// ubusd.
func (c *conn) removeObjects(parent context.Context, budget time.Duration) {
	c.mu.Lock()
	registered := append([]registeredObject(nil), c.registered...)
	c.mu.Unlock()
	if len(registered) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()
	for _, ro := range registered {
		attrs := [][]byte{encodeBlobAttr(AttrObjID, encodeUint32(ro.id))}
		_, status, err := c.request(ctx, MsgRemoveObject, 0, attrs...)
		if err != nil || status != StatusOK {
			c.log.Debug("объект не снят", "object", ro.name, "error", err, "status", status)
			continue
		}
	}
	c.log.Info("объекты сняты при остановке", "objects", len(registered))

	c.mu.Lock()
	c.objIDs = make(map[string]uint32)
	c.byID = make(map[uint32]Object)
	c.registered = nil
	c.mu.Unlock()
}

func (c *conn) waitHandlers(grace time.Duration) {
	done := make(chan struct{})
	go func() {
		c.handlers.Wait()
		close(done)
	}()
	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		c.log.Warn("активные обработчики не завершились за отведённое время", "grace", grace.String())
	}
}

// startReader запускает цикл чтения. Вызывается один раз после HELLO.
func (c *conn) startReader(ctx context.Context) {
	c.readerErr = make(chan error, 1)
	go func() { c.readerErr <- c.readLoop(ctx) }()
}

// waitReader ждёт завершения цикла чтения (ошибка соединения или Close).
func (c *conn) waitReader() error {
	if c.readerErr == nil {
		return nil
	}
	return <-c.readerErr
}

func (c *conn) readLoop(ctx context.Context) error {
	for {
		msg, err := readMessage(c.nc)
		if err != nil {
			return err
		}
		if err := c.handleMessage(ctx, msg); err != nil {
			return err
		}
	}
}

func (c *conn) handleMessage(ctx context.Context, msg *Message) error {
	switch msg.Type {
	case MsgData, MsgStatus:
		c.deliverReply(msg)
		return nil
	case MsgInvoke:
		c.handleInvoke(ctx, msg)
		return nil
	case MsgHello:
		return fmt.Errorf("ubus: unexpected HELLO on established connection")
	case MsgPing:
		c.log.Debug("получен PING от ubusd")
		return nil
	default:
		c.log.Debug("получено неожидаемое сообщение", "type", msg.Type)
		return nil
	}
}

// deliverReply передаёт ответ ожидающему запросу. Ответ без запроса — не
// ошибка: он мог прийти после таймаута или отмены.
func (c *conn) deliverReply(msg *Message) {
	key := callKey{seq: msg.Seq, peer: msg.Peer}

	c.mu.Lock()
	p := c.pending[key]
	c.mu.Unlock()
	if p == nil {
		c.log.Debug("ответ без ожидающего запроса", "seq", msg.Seq, "peer", msg.Peer, "type", msg.Type)
		return
	}

	ev := callEvent{}
	if msg.Type == MsgStatus {
		code := StatusUnknownError
		if v, ok := messageAttrUint32(msg, AttrStatus); ok {
			code = int32(v)
		}
		ev.status = &code
	} else {
		ev.msg = msg
	}

	select {
	case p.events <- ev:
	default:
		c.log.Warn("очередь ответов запроса переполнена", "seq", msg.Seq, "peer", msg.Peer)
	}
}

func (c *conn) handleInvoke(ctx context.Context, msg *Message) {
	if c.closing.Load() {
		c.log.Debug("вызов отброшен: соединение останавливается")
		return
	}

	objID, ok := messageAttrUint32(msg, AttrObjID)
	if !ok {
		// Без OBJID ответить нельзя: ubusd не примет ответ без него.
		c.log.Warn("вызов без OBJID отброшен")
		return
	}

	noReply := false
	if v, ok := msg.attr(AttrNoReply); ok && len(v) == 1 {
		noReply = v[0] != 0
	}

	method, hasMethod := messageAttrString(msg, AttrMethod)
	if !hasMethod {
		// libubus: INVOKE без METHOD → UBUS_STATUS_INVALID_ARGUMENT.
		c.log.Warn("вызов без METHOD", "object_id", objID)
		if !noReply {
			c.sendStatus(objID, msg.Seq, msg.Peer, StatusInvalidArgument)
		}
		return
	}
	inv := Invoke{
		Seq:     msg.Seq,
		Peer:    msg.Peer,
		ObjID:   objID,
		Method:  method,
		NoReply: noReply,
	}

	if dataPayload, hasData := msg.attr(AttrData); hasData {
		inv.HasData = true
		table, err := parseMsgTable(dataPayload)
		if err != nil {
			// Повреждённое тело: ответ транспортным кодом 2, без разбора SID и
			// без обращения к авторизации.
			c.log.Warn("повреждённые аргументы вызова", "object_id", objID, "method", method, "error", err)
			if !noReply {
				c.sendStatus(objID, msg.Seq, msg.Peer, StatusInvalidArgument)
			}
			return
		}
		inv.Data = table
	}

	obj, ok := c.objectByID(objID)
	if !ok {
		c.log.Warn("вызов для незарегистрированного объекта", "object_id", objID, "method", method)
		if !noReply {
			c.sendStatus(objID, msg.Seq, msg.Peer, StatusNotFound)
		}
		return
	}

	c.handlers.Add(1)
	go func() {
		defer c.handlers.Done()
		select {
		case c.sem <- struct{}{}:
			defer func() { <-c.sem }()
		case <-ctx.Done():
			return
		}
		reply := c.disp.Handle(ctx, obj, inv)
		if reply == nil {
			return
		}
		c.sendReply(objID, inv, reply)
	}()
}

// sendReply отправляет ответ на входящий вызов. Для DATA-ответа вслед за DATA
// отправляется STATUS 0 — так же поступает libubus
// (ubus_complete_deferred_request): без него вызывающая сторона ждёт
// завершения запроса до таймаута.
func (c *conn) sendReply(objID uint32, inv Invoke, reply *Reply) {
	if reply.IsStatus {
		c.sendStatus(objID, inv.Seq, inv.Peer, reply.Status)
		return
	}
	if reply.Data == nil {
		c.sendStatus(objID, inv.Seq, inv.Peer, StatusNoData)
		return
	}

	attrs := [][]byte{
		encodeBlobAttr(AttrObjID, encodeUint32(objID)),
		encodeBlobAttr(AttrData, reply.Data.marshal()),
	}
	if err := c.send(MsgData, inv.Seq, inv.Peer, attrs...); err != nil {
		c.log.Warn("не удалось отправить ответ", "object_id", objID, "error", err)
		return
	}
	c.sendStatus(objID, inv.Seq, inv.Peer, StatusOK)
}

func (c *conn) sendStatus(objID uint32, seq uint16, peer uint32, code int32) {
	attrs := [][]byte{
		encodeBlobAttr(AttrObjID, encodeUint32(objID)),
		encodeBlobAttr(AttrStatus, encodeUint32(uint32(code))),
	}
	if err := c.send(MsgStatus, seq, peer, attrs...); err != nil {
		c.log.Debug("не удалось отправить статус", "object_id", objID, "status", code, "error", err)
	}
}

func (c *conn) send(typ uint8, seq uint16, peer uint32, attrs ...[]byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.nc.SetWriteDeadline(time.Now().Add(c.cfg.RequestTimeout))
	err := writeMessage(c.nc, typ, seq, peer, attrs...)
	_ = c.nc.SetWriteDeadline(time.Time{})
	return err
}

// request отправляет запрос и ждёт завершения (STATUS), собирая DATA-сообщения.
// Ключ ожидания — (seq, peer), как в ubus_find_request.
func (c *conn) request(ctx context.Context, typ uint8, peer uint32, attrs ...[]byte) ([]*Message, int32, error) {
	seq := uint16(c.seq.Add(1))
	key := callKey{seq: seq, peer: peer}

	p := &pendingCall{events: make(chan callEvent, 8)}
	c.mu.Lock()
	c.pending[key] = p
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, key)
		c.mu.Unlock()
	}()

	if err := c.send(typ, seq, peer, attrs...); err != nil {
		return nil, 0, err
	}

	// Если у вызывающего есть свой дедлайн (авторизация: 2 с), он и является
	// границей запроса. RequestTimeout применяется только к запросам без
	// дедлайна — регистрации и снятию объектов при старте и остановке.
	actx := ctx
	cancel := func() {}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		actx, cancel = context.WithTimeout(ctx, c.cfg.RequestTimeout)
	}
	defer cancel()

	var data []*Message
	for {
		select {
		case ev := <-p.events:
			if ev.status != nil {
				return data, *ev.status, nil
			}
			if ev.msg != nil {
				data = append(data, ev.msg)
			}
		case <-actx.Done():
			return nil, 0, actx.Err()
		}
	}
}

// Lookup — транспортный примитив поиска объекта по пути (UBUS_MSG_LOOKUP).
// Используется реализацией Authorizer в E3; в E2 не вызывается.
func (c *conn) Lookup(ctx context.Context, path string) (uint32, error) {
	attrs := [][]byte{encodeBlobAttr(AttrObjPath, append([]byte(path), 0))}
	msgs, status, err := c.request(ctx, MsgLookup, 0, attrs...)
	if err != nil {
		return 0, err
	}
	if status != StatusOK {
		return 0, fmt.Errorf("ubus: lookup %s: status %d", path, status)
	}
	for _, m := range msgs {
		if id, ok := messageAttrUint32(m, AttrObjID); ok {
			return id, nil
		}
	}
	return 0, ErrObjectNotFound
}

// Call — транспортный примитив вызова метода (UBUS_MSG_INVOKE). payload —
// таблица blobmsg с аргументами. Возвращает DATA-сообщения и статус завершения.
// Семантика session.access и коды отказа в E2 не реализуются.
func (c *conn) Call(ctx context.Context, objID uint32, method string, payload []byte) ([]*Message, int32, error) {
	attrs := [][]byte{
		encodeBlobAttr(AttrObjID, encodeUint32(objID)),
		encodeBlobAttr(AttrMethod, append([]byte(method), 0)),
		encodeBlobAttr(AttrData, payload),
	}
	return c.request(ctx, MsgInvoke, objID, attrs...)
}

// Caller — интерфейс исходящих вызовов ubus, который будет использовать
// реализация Authorizer на этапе E3.
type Caller interface {
	Lookup(ctx context.Context, path string) (uint32, error)
	Call(ctx context.Context, objID uint32, method string, payload []byte) ([]*Message, int32, error)
}

var _ Caller = (*conn)(nil)

func encodeUint32(v uint32) []byte {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, v)
	return buf
}
