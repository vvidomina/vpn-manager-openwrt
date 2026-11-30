// Package ubus — минимальная реализация протокола ubus на чистом Go.
//
// Значения констант сверены с закреплёнными исходниками:
//   - ubus 24864e7840b3a02a9ef76284a373f6b2f00b8a9b: ubusmsg.h (типы сообщений,
//     атрибуты, статусы, struct ubus_msghdr);
//   - libubox ff13b89e (фактически установленный на устройстве): blob.h
//     (struct blob_attr, маски id/len, выравнивание 4), blobmsg.h/blobmsg.c
//     (struct blobmsg_hdr, blobmsg_hdrlen, типы blobmsg).
//
// Пакет не использует cgo и не линкуется с libubus/libubox.
package ubus

// Версия протокола: единственное допустимое значение в заголовке (ubusmsg.h,
// ubus_validate_hdr и ubus_msg_init в libubus/libubus-io.c).
const ProtocolVersion uint8 = 0

// Размер заголовка ubus: version u8 | type u8 | seq u16 (BE) | peer u32 (BE).
const HeaderSize = 8

// Типы сообщений (enum ubus_msg_type, ubusmsg.h).
const (
	MsgHello        uint8 = 0
	MsgStatus       uint8 = 1
	MsgData         uint8 = 2
	MsgPing         uint8 = 3
	MsgLookup       uint8 = 4
	MsgInvoke       uint8 = 5
	MsgAddObject    uint8 = 6
	MsgRemoveObject uint8 = 7
	MsgSubscribe    uint8 = 8
	MsgUnsubscribe  uint8 = 9
	MsgNotify       uint8 = 10
	MsgMonitor      uint8 = 11
)

// Атрибуты сообщения (enum ubus_msg_attr, ubusmsg.h).
const (
	AttrUnspec      uint32 = 0
	AttrStatus      uint32 = 1
	AttrObjPath     uint32 = 2
	AttrObjID       uint32 = 3
	AttrMethod      uint32 = 4
	AttrObjType     uint32 = 5
	AttrSignature   uint32 = 6
	AttrData        uint32 = 7
	AttrTarget      uint32 = 8
	AttrActive      uint32 = 9
	AttrNoReply     uint32 = 10
	AttrSubscribers uint32 = 11
	AttrUser        uint32 = 12
	AttrGroup       uint32 = 13
)

// Коды статусов (enum ubus_msg_status, ubusmsg.h).
const (
	StatusOK               int32 = 0
	StatusInvalidCommand   int32 = 1
	StatusInvalidArgument  int32 = 2
	StatusMethodNotFound   int32 = 3
	StatusNotFound         int32 = 4
	StatusNoData           int32 = 5
	StatusPermissionDenied int32 = 6
	StatusTimeout          int32 = 7
	StatusNotSupported     int32 = 8
	StatusUnknownError     int32 = 9
	StatusConnectionFailed int32 = 10
	StatusNoMemory         int32 = 11
	StatusParseError       int32 = 12
	StatusSystemError      int32 = 13
)

// Типы blobmsg (enum blobmsg_type, libubox blobmsg.h).
// BLOBMSG_TYPE_BOOL — алиас INT8.
const (
	TypeUnspec uint32 = 0
	TypeArray  uint32 = 1
	TypeTable  uint32 = 2
	TypeString uint32 = 3
	TypeInt64  uint32 = 4
	TypeInt32  uint32 = 5
	TypeInt16  uint32 = 6
	TypeInt8   uint32 = 7
	TypeDouble uint32 = 8
)

// TypeBool — алиас BLOBMSG_TYPE_BOOL (== INT8).
const TypeBool = TypeInt8

// Ограничения разбора. Значения — проектное решение, а не константы ubus:
// протокол сам по себе не ограничивает ни размер сообщения, ни вложенность.
// Границы выбраны так, чтобы сообщение гарантированно укладывалось в лимиты
// приложения (№12 §1: тело запроса ≤ 256 КБ) и не позволяли неограниченно
// выделять память при разборе недоверенных данных.
const (
	// MaxMessageSize — максимальная длина blob-части сообщения (без заголовка).
	// 1 МиБ — тот же порядок, что UBUS_MAX_MSGLEN в libubus.
	MaxMessageSize = 1 << 20
	// MaxValueLen — предел одной строки/бинарного значения (256 КиБ, №12 §1).
	MaxValueLen = 256 << 10
	// MaxBlobDepth — максимальная вложенность table/array.
	MaxBlobDepth = 8
	// MaxTableAttrs — максимальное число атрибутов в одной таблице/массиве.
	MaxTableAttrs = 1024
	// MaxNameLen — предел имени атрибута blobmsg (поле namelen u16 в ubusd
	// ограничено проверкой blobmsg_check_attr; 255 — практический предел).
	MaxNameLen = 255
)

// Коды ошибок прикладного уровня (№12 §1). Транспортные коды ubus
// (Status*) не подменяются этими значениями.
const (
	CodeInvalidArgument = "VM_ERR_INVALID_ARGUMENT"
	CodeForbidden       = "VM_ERR_FORBIDDEN"
	CodeUnsupported     = "VM_ERR_UNSUPPORTED"
	CodeInternal        = "VM_ERR_INTERNAL"
)
