## A. Как адаптер декодирует raw JSON
12:	"google.golang.org/protobuf/encoding/protojson"
45:	unmarshaler = protojson.UnmarshalOptions{DiscardUnknown: true}
46:	marshaler   = protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}
136:// validateNotificationSequence проверяет тип sequence до protojson: для int64
137:// protojson принимает и число, и строку, поэтому "1" иначе неотличимо от 1.
140:	if err := json.Unmarshal(raw, &fields); err != nil {
148:	if err := json.Unmarshal(value, &sequence); err != nil || sequence <= 0 {
166:	if err := unmarshaler.Unmarshal(raw, &req); err != nil {
196:	if err := unmarshaler.Unmarshal(raw, req); err != nil {

## B. Полный список case (включая идентификаторы)
83:	case "/v1/product/create":
85:	case "/v1/product/list":
87:	case "/v1/product/info":
89:	case "/v1/product/update":
91:	case "/v1/stock/info":
93:	case "/v1/stock/set":
95:	case "/v1/stock/receive":
98:	case "/v1/cart/item/add":
100:	case "/v1/cart/item/set":
102:	case "/v1/cart/item/delete":
104:	case "/v1/cart/clear":
106:	case "/v1/cart/list":
108:	case "/v1/cart/checkout":
111:	case "/v1/order/create":
113:	case "/v1/order/info":
115:	case "/v1/order/list":
117:	case "/v1/order/pay":
119:	case "/v1/order/cancel":
122:	case "/v1/notifications/telegram/bind":
125:	case notificationSendPath:
216:	case codes.Internal, codes.Unknown, codes.DataLoss:
--- cart/api/cart/v1/cart.proto :: AddItemRequest
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
  string sku = 2 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];
  uint32 count = 3 [json_name = "count", (buf.validate.field).uint32 = {gte: 1, lte: 1000}];

--- cart/api/cart/v1/cart.proto :: DeleteItemRequest
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
  string sku = 2 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];

--- cart/api/cart/v1/cart.proto :: ListCartRequest
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];

--- cart/api/cart/v1/cart.proto :: ClearCartRequest
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];

--- cart/api/cart/v1/cart.proto :: CheckoutCartRequest
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
  string request_id = 2 [json_name = "request_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];

--- cart/api/cart/v1/cart.proto :: SetItemQuantityRequest
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
  string sku = 2 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];
  uint32 count = 3 [json_name = "count", (buf.validate.field).uint32 = {gte: 1, lte: 1000}];

--- loms/api/loms/v1/loms.proto :: CreateOrderRequest
string user_id    = 1 [json_name = "user_id",    (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
  repeated ItemInput items = 2 [json_name = "items", (buf.validate.field).repeated.min_items = 1];
  string request_id = 3 [json_name = "request_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];

--- loms/api/loms/v1/loms.proto :: GetOrderRequest
string order_id = 1 [json_name = "order_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];

--- loms/api/loms/v1/loms.proto :: PayOrderRequest
string order_id = 1 [json_name = "order_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];

--- loms/api/loms/v1/loms.proto :: CancelOrderRequest
string order_id = 1 [json_name = "order_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];

--- loms/api/loms/v1/loms.proto :: ListOrdersRequest
string user_id        = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
  string after_order_id = 2 [json_name = "after_order_id", (buf.validate.field) = {ignore: IGNORE_IF_ZERO_VALUE, string: {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}}];
  uint32 limit          = 3 [json_name = "limit", (buf.validate.field).uint32.lte = 100];

--- loms/api/product/v1/product.proto :: CreateProductRequest
string sku = 1 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];
  string name = 2 [json_name = "name", (buf.validate.field).string = {min_len: 1, max_len: 255, pattern: "\\S"}];
  uint32 price = 3 [json_name = "price", (buf.validate.field).uint32 = {gte: 1, lte: 1000000}];

--- loms/api/product/v1/product.proto :: GetProductRequest
string sku = 1 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];

--- loms/api/product/v1/product.proto :: ListProductsRequest
string after_sku = 1 [json_name = "after_sku", (buf.validate.field) = {ignore: IGNORE_IF_ZERO_VALUE, string: {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}}];
  uint32 limit = 2 [json_name = "limit", (buf.validate.field).uint32.lte = 100];

--- loms/api/product/v1/product.proto :: UpdateProductRequest
string sku = 1 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];
  string name = 2 [json_name = "name", (buf.validate.field).string = {min_len: 1, max_len: 255, pattern: "\\S"}];
  uint32 price = 3 [json_name = "price", (buf.validate.field).uint32 = {gte: 1, lte: 1000000}];
  bool active = 4 [json_name = "active"];

--- loms/api/stocks/v1/stocks.proto :: GetStockRequest
string sku = 1 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];

--- loms/api/stocks/v1/stocks.proto :: SetStockRequest
string sku = 1 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];
  uint64 count = 2 [json_name = "count", (buf.validate.field).uint64.lte = 1000000000];

--- loms/api/stocks/v1/stocks.proto :: ReceiveStockRequest
string sku = 1 [json_name = "sku", (buf.validate.field).string = {min_len: 1, max_len: 64, pattern: "^[A-Za-z0-9][A-Za-z0-9_-]*$"}];
  uint64 count = 2 [json_name = "count", (buf.validate.field).uint64 = {gte: 1, lte: 1000000000}];
  string operation_id = 3 [json_name = "operation_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];

--- notifier/api/v1/notifier.proto :: BindTelegramRequest
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
  // chat_id — строка из десятичных цифр, может быть отрицательным (группы).
  // Регулярка отсекает мусор на границе; то, что значение ненулевое и влезает
  // в int64, проверяет usecase: это уже бизнес-инвариант, а не формат.
  string chat_id = 2 [json_name = "chat_id", (buf.validate.field).string = {min_len: 1, max_len: 32, pattern: "^-?[0-9]+$"}];

--- notifier/api/v1/notifier.proto :: OrderStatusChangedNotificationRequest
string order_id = 1 [json_name = "order_id", (buf.validate.field).string = {min_len: 1}];
  string user_id  = 2 [json_name = "user_id",  (buf.validate.field).string = {min_len: 1}];
  string status   = 3 [json_name = "status",   (buf.validate.field).string = {min_len: 1}];
  // event_id — ключ дедупликации inbox. Обязателен и должен быть UUIDv7.
  string event_id = 4 [json_name = "event_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
  // sequence — номер уведомления внутри заказа, начиная с 1.
  int64 sequence = 5 [json_name = "sequence", (buf.validate.field).int64 = {gt: 0}];


## D. Где живут заказы и есть ли user_id
loms/migrations/00003_orders_and_payments.sql:8:    user_id VARCHAR(255) NOT NULL,
loms/migrations/00003_orders_and_payments.sql:16:CREATE INDEX idx_orders_user_id ON loms.orders(user_id);
loms/migrations/00003_orders_and_payments.sql:67:    user_id VARCHAR(255) NOT NULL,
30:		_, _ = exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('loms_order:' || $1))`, orderID)
35:		SELECT order_id, user_id, status, total_amount_minor, currency, created_at, updated_at
36:		FROM loms.orders WHERE order_id = $1
58:	rows, err := exec.Query(ctx, `SELECT sku, count, name, price_minor FROM loms.order_items WHERE order_id = $1`, orderID)
72:		SELECT payment_id, external_id, amount_minor, currency, status, antifraud_risk_score, antifraud_model_version, antifraud_decline_reason
73:		FROM loms.payments WHERE order_id = $1
98:	hRows, err := exec.Query(ctx, `SELECT status, occurred_at FROM loms.order_status_history WHERE order_id = $1 ORDER BY occurred_at ASC`, orderID)
122:	_, _ = exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('loms_order_request:' || $1))`, requestID)
125:	err := exec.QueryRow(ctx, `SELECT request_id, user_id, order_id FROM loms.orders WHERE request_id = $1`, requestID).
135:	rows, err := exec.Query(ctx, `SELECT sku, count FROM loms.order_items WHERE order_id = $1`, req.OrderID)
155:		INSERT INTO loms.orders (order_id, request_id, user_id, status, total_amount_minor, currency, created_at, updated_at)
181:		UPDATE loms.orders SET status = $2, total_amount_minor = $3, currency = $4, updated_at = $5 WHERE order_id = $1
203:			ON CONFLICT (external_id) DO UPDATE
223:		SELECT order_id, user_id, status, total_amount_minor, currency, created_at, updated_at
224:		FROM loms.orders WHERE user_id = $1 AND order_id > $2 ORDER BY order_id ASC LIMIT $3

## E. Config/роли/ошибки/env в authn
package authn

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrUnauthorized = errors.New("authentication required")
	ErrUnavailable  = errors.New("identity provider unavailable")
	userPattern     = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

const (
	Customer        = "customer"
	Manager         = "catalog_manager"
	Ingest          = "notification_ingest"
	maxKeys         = 64
	maxKeyBytes     = 1 << 20
	minRSABits      = 2048
	maxTokenBytes   = 16 << 10
	keyTimeout      = 2 * time.Second
	defaultCacheTTL = 5 * time.Minute
	refreshCooldown = 5 * time.Second
	clockLeeway     = 5 * time.Second
)

type Config struct {
	Issuer   string
	Audience string
	JWKSURL  string
}

type Principal struct {
	Issuer  string   `json:"-"`
	Subject string   `json:"-"`
	UserID  string   `json:"user_id"`
	Roles   []string `json:"roles"`
	Service bool     `json:"-"`
}

func (p Principal) Has(role string) bool {
	if p.Service != (role == Ingest) {
		return false
	}

23:	ErrUnauthorized = errors.New("authentication required")
24:	ErrUnavailable  = errors.New("identity provider unavailable")
29:	Customer        = "customer"
30:	Manager         = "catalog_manager"
31:	Ingest          = "notification_ingest"
57:	if p.Service != (role == Ingest) {
93:		Issuer:   os.Getenv("AUTH_ISSUER"),
94:		Audience: os.Getenv("AUTH_AUDIENCE"),
95:		JWKSURL:  os.Getenv("AUTH_JWKS_URL"),
117:				return http.ErrUseLastResponse
127:		return "", ErrUnauthorized
133:		return "", ErrUnauthorized
141:		return Principal{}, ErrUnauthorized
153:				return nil, ErrUnauthorized
167:		if errors.Is(err, ErrUnavailable) {
168:			return Principal{}, ErrUnavailable
171:		return Principal{}, ErrUnauthorized
175:		return Principal{}, ErrUnauthorized
187:		return Principal{}, ErrUnauthorized
210:			return nil, ErrUnavailable
213:		return nil, ErrUnauthorized
221:		return nil, ErrUnavailable
230:	return nil, ErrUnauthorized
249:		return nil, ErrUnavailable
255:		return nil, ErrUnavailable
263:		return nil, ErrUnavailable
288:			return nil, ErrUnavailable
298:		return nil, ErrUnavailable
