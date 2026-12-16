# Security inventory — Этап 0 (автогенерация)

## 1. RPC из .proto

| FullMethod | Тип | Request → Response | Файл |
|---|---|---|---|
| `/ecommerce.billing.v1.Billing/CreatePayment` | unary | CreatePaymentRequest → Payment | billing/api/billing/v1/billing.proto |
| `/ecommerce.billing.v1.Billing/GetPayment` | unary | GetPaymentRequest → Payment | billing/api/billing/v1/billing.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/AddItem` | unary | AddItemRequest → google.protobuf.Empty | cart/api/cart/v1/cart.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/CheckoutCart` | unary | CheckoutCartRequest → CheckoutCartResponse | cart/api/cart/v1/cart.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/ClearCart` | unary | ClearCartRequest → google.protobuf.Empty | cart/api/cart/v1/cart.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/DeleteItem` | unary | DeleteItemRequest → google.protobuf.Empty | cart/api/cart/v1/cart.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/ListCart` | unary | ListCartRequest → ListCartResponse | cart/api/cart/v1/cart.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/SetItemQuantity` | unary | SetItemQuantityRequest → google.protobuf.Empty | cart/api/cart/v1/cart.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/CancelOrder` | unary | CancelOrderRequest → google.protobuf.Empty | loms/api/loms/v1/loms.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/CreateOrder` | unary | CreateOrderRequest → CreateOrderResponse | loms/api/loms/v1/loms.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/GetOrder` | unary | GetOrderRequest → GetOrderResponse | loms/api/loms/v1/loms.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/ListOrders` | unary | ListOrdersRequest → ListOrdersResponse | loms/api/loms/v1/loms.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/PayOrder` | unary | PayOrderRequest → google.protobuf.Empty | loms/api/loms/v1/loms.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.notifier.v1.Notifier/BindTelegram` | unary | BindTelegramRequest → google.protobuf.Empty | notifier/api/v1/notifier.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.notifier.v1.Notifier/SendOrderStatusChangedNotification` | unary | OrderStatusChangedNotificationRequest → google.protobuf.Empty | notifier/api/v1/notifier.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.product.v1.ProductService/CreateProduct` | unary | CreateProductRequest → CreateProductResponse | loms/api/product/v1/product.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.product.v1.ProductService/GetProduct` | unary | GetProductRequest → GetProductResponse | loms/api/product/v1/product.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.product.v1.ProductService/ListProducts` | unary | ListProductsRequest → ListProductsResponse | loms/api/product/v1/product.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.product.v1.ProductService/UpdateProduct` | unary | UpdateProductRequest → google.protobuf.Empty | loms/api/product/v1/product.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.stocks.v1.Stocks/GetStock` | unary | GetStockRequest → GetStockResponse | loms/api/stocks/v1/stocks.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.stocks.v1.Stocks/ReceiveStock` | unary | ReceiveStockRequest → google.protobuf.Empty | loms/api/stocks/v1/stocks.proto |
| `/github.com.igoroutine_courses.microservices.ecommerce.stocks.v1.Stocks/SetStock` | unary | SetStockRequest → google.protobuf.Empty | loms/api/stocks/v1/stocks.proto |

Всего RPC: **22**

## 2. FullMethod-константы из pkg/generated (источник истины)

```
```

Строковые литералы методов:
```
/ecommerce.billing.v1.Billing/CreatePayment
/ecommerce.billing.v1.Billing/GetPayment
/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/AddItem
/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/CheckoutCart
/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/ClearCart
/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/DeleteItem
/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/ListCart
/github.com.igoroutine_courses.microservices.ecommerce.cart.v1.Cart/SetItemQuantity
/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/CancelOrder
/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/CreateOrder
/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/GetOrder
/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/ListOrders
/github.com.igoroutine_courses.microservices.ecommerce.loms.v1.Loms/PayOrder
/github.com.igoroutine_courses.microservices.ecommerce.notifier.v1.Notifier/BindTelegram
/github.com.igoroutine_courses.microservices.ecommerce.notifier.v1.Notifier/SendOrderStatusChangedNotification
/github.com.igoroutine_courses.microservices.ecommerce.product.v1.ProductService/CreateProduct
/github.com.igoroutine_courses.microservices.ecommerce.product.v1.ProductService/GetProduct
/github.com.igoroutine_courses.microservices.ecommerce.product.v1.ProductService/ListProducts
/github.com.igoroutine_courses.microservices.ecommerce.product.v1.ProductService/UpdateProduct
/github.com.igoroutine_courses.microservices.ecommerce.stocks.v1.Stocks/GetStock
/github.com.igoroutine_courses.microservices.ecommerce.stocks.v1.Stocks/ReceiveStock
/github.com.igoroutine_courses.microservices.ecommerce.stocks.v1.Stocks/SetStock
```

## 3. Подозрительные поля в message (.proto)

### `billing/api/billing/v1/billing.proto` :: `CreatePaymentRequest`
```proto
int64 amount_minor = 3 [json_name = "amount_minor"];
string user_id = 5 [json_name = "user_id"];
```

### `billing/api/billing/v1/billing.proto` :: `GetPaymentRequest`
```proto
PAYMENT_STATUS_UNSPECIFIED = 0;
PAYMENT_STATUS_SUCCEEDED = 1;
PAYMENT_STATUS_DECLINED = 2;
```

### `billing/api/billing/v1/billing.proto` :: `Payment`
```proto
string payment_id = 1 [json_name = "payment_id"];
int64 amount_minor = 4 [json_name = "amount_minor"];
PaymentStatus status = 6 [json_name = "status"];
string user_id = 11 [json_name = "user_id"];
```

### `cart/api/cart/v1/cart.proto` :: `Item`
```proto
uint32 price = 4 [json_name = "price"];
```

### `cart/api/cart/v1/cart.proto` :: `AddItemRequest`
```proto
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `cart/api/cart/v1/cart.proto` :: `DeleteItemRequest`
```proto
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `cart/api/cart/v1/cart.proto` :: `ListCartRequest`
```proto
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `cart/api/cart/v1/cart.proto` :: `ListCartResponse`
```proto
uint32 total_price = 2 [json_name = "total_price"];
```

### `cart/api/cart/v1/cart.proto` :: `ClearCartRequest`
```proto
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `cart/api/cart/v1/cart.proto` :: `CheckoutCartRequest`
```proto
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `cart/api/cart/v1/cart.proto` :: `SetItemQuantityRequest`
```proto
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `loms/api/loms/v1/loms.proto` :: `Item`
```proto
uint32 price = 4 [json_name = "price"];
```

### `loms/api/loms/v1/loms.proto` :: `Transition`
```proto
OrderStatus status = 1 [json_name = "status"];
```

### `loms/api/loms/v1/loms.proto` :: `PaymentSummary`
```proto
string payment_id   = 1 [json_name = "payment_id"];
uint64 amount_minor = 3 [json_name = "amount_minor"];
string status       = 5 [json_name = "status"];
```

### `loms/api/loms/v1/loms.proto` :: `Order`
```proto
string user_id            = 2  [json_name = "user_id"];
OrderStatus status        = 3  [json_name = "status"];
uint64 total_amount_minor = 5  [json_name = "total_amount_minor"];
PaymentSummary payment    = 7  [json_name = "payment"];
repeated PaymentSummary payments = 8 [json_name = "payments"];
```

### `loms/api/loms/v1/loms.proto` :: `CreateOrderRequest`
```proto
string user_id    = 1 [json_name = "user_id",    (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `loms/api/loms/v1/loms.proto` :: `ListOrdersRequest`
```proto
string user_id        = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `loms/api/product/v1/product.proto` :: `Product`
```proto
uint32 price = 3 [json_name = "price"];
```

### `loms/api/product/v1/product.proto` :: `CreateProductRequest`
```proto
uint32 price = 3 [json_name = "price", (buf.validate.field).uint32 = {gte: 1, lte: 1000000}];
```

### `loms/api/product/v1/product.proto` :: `GetProductResponse`
```proto
uint32 price = 3 [json_name = "price"];
```

### `loms/api/product/v1/product.proto` :: `UpdateProductRequest`
```proto
uint32 price = 3 [json_name = "price", (buf.validate.field).uint32 = {gte: 1, lte: 1000000}];
```

### `notifier/api/v1/notifier.proto` :: `BindTelegramRequest`
```proto
string user_id = 1 [json_name = "user_id", (buf.validate.field).string = {uuid: true, pattern: "(?i)^.{14}7.{4}[89ab]"}];
```

### `notifier/api/v1/notifier.proto` :: `OrderStatusChangedNotificationRequest`
```proto
string user_id  = 2 [json_name = "user_id",  (buf.validate.field).string = {min_len: 1}];
string status   = 3 [json_name = "status",   (buf.validate.field).string = {min_len: 1}];
```

## 4. Gateway adapter

### 4.1 Внутренние пути (что приходит в `Call`)
```
  33: notificationSendPath    = "/v1/notifications/send"
  83: case "/v1/product/create":
  85: case "/v1/product/list":
  87: case "/v1/product/info":
  89: case "/v1/product/update":
  91: case "/v1/stock/info":
  93: case "/v1/stock/set":
  95: case "/v1/stock/receive":
  98: case "/v1/cart/item/add":
 100: case "/v1/cart/item/set":
 102: case "/v1/cart/item/delete":
 104: case "/v1/cart/clear":
 106: case "/v1/cart/list":
 108: case "/v1/cart/checkout":
 111: case "/v1/order/create":
 113: case "/v1/order/info":
 115: case "/v1/order/list":
 117: case "/v1/order/pay":
 119: case "/v1/order/cancel":
 122: case "/v1/notifications/telegram/bind":
```

### 4.2 JSON-теги входных DTO адаптера
```
```

## 5. Экспортированный API gateway/internal/authn
```go
const (
type Config struct {
type Principal struct {
func (p Principal) Has(role string) bool {
type Verifier struct {
func FromEnv() (*Verifier, error) {
func New(cfg Config) (*Verifier, error) {
func ParseBearer(values []string) (string, error) {
func (v *Verifier) Verify(ctx context.Context, raw string) (Principal, error) {
func WithPrincipal(ctx context.Context, p Principal, token string) context.Context {
func Current(ctx context.Context) (Principal, bool) {
func Token(ctx context.Context) string {
```

## 6. httpapi: токен, principal, /v1/me
```
gateway/internal/httpapi/cors.go:35: w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Authorization")
gateway/internal/httpapi/cors_test.go:56: r.Header.Set("Access-Control-Request-Headers", "Authorization")
gateway/internal/httpapi/security.go:20: Verify(context.Context, string) (authn.Principal, error)
gateway/internal/httpapi/security.go:160: values := r.Header.Values("Authorization")
gateway/internal/httpapi/security.go:166: token, err := authn.ParseBearer(values)
gateway/internal/httpapi/security.go:169: w.Header().Set("WWW-Authenticate", "Bearer")
gateway/internal/httpapi/security.go:180: if errors.Is(err, authn.ErrUnavailable) {
gateway/internal/httpapi/security.go:187: w.Header().Set("WWW-Authenticate", "Bearer")
gateway/internal/httpapi/security.go:211: return authn.WithPrincipal(r.Context(), p, token), nil
gateway/internal/httpapi/security.go:218: p, ok := authn.Current(ctx)
gateway/internal/httpapi/security_test.go:15: type verifierFunc func(context.Context, string) (authn.Principal, error)
gateway/internal/httpapi/security_test.go:17: func (f verifierFunc) Verify(ctx context.Context, token string) (authn.Principal, error) {
gateway/internal/httpapi/security_test.go:23: name, authorization string
gateway/internal/httpapi/security_test.go:24: principal           authn.Principal
gateway/internal/httpapi/security_test.go:34: authorization: "Basic x",
gateway/internal/httpapi/security_test.go:39: authorization: "Bearer x",
gateway/internal/httpapi/security_test.go:40: err:           authn.ErrUnauthorized,
gateway/internal/httpapi/security_test.go:45: authorization: "Bearer x",
gateway/internal/httpapi/security_test.go:46: err:           authn.ErrUnavailable,
gateway/internal/httpapi/security_test.go:51: authorization: "Bearer x",
gateway/internal/httpapi/security_test.go:56: authorization: "Bearer x",
gateway/internal/httpapi/security_test.go:57: principal:     authn.Principal{Roles: []string{authn.Customer}},
gateway/internal/httpapi/security_test.go:67: verifier := verifierFunc(func(context.Context, string) (authn.Principal, error) {
gateway/internal/httpapi/security_test.go:81: if tc.authorization != "" {
gateway/internal/httpapi/security_test.go:82: req.Header.Set("Authorization", tc.authorization)
gateway/internal/httpapi/security_test.go:85: req.Header.Set("X-Roles", authn.Manager)
gateway/internal/httpapi/security_test.go:102: if authn.Token(ctx) != "original" {
gateway/internal/httpapi/security_test.go:108: verifier := verifierFunc(func(context.Context, string) (authn.Principal, error) {
gateway/internal/httpapi/security_test.go:109: return authn.Principal{
gateway/internal/httpapi/security_test.go:112: Roles:   []string{authn.Customer},
gateway/internal/httpapi/security_test.go:128: req.Header.Set("Authorization", "Bearer original")
gateway/internal/httpapi/security_test.go:176: verifier := verifierFunc(func(context.Context, string) (authn.Principal, error) {
gateway/internal/httpapi/security_test.go:177: return authn.Principal{Roles: []string{authn.Manager}}, nil
gateway/internal/httpapi/security_test.go:197: req.Header.Set("Authorization", "Bearer original")
gateway/internal/httpapi/server.go:70: pattern:   "GET /v1/me",
gateway/internal/httpapi/server.go:76: role:      authn.Ingest,
gateway/internal/httpapi/server.go:89: role:           authn.Manager,
gateway/internal/httpapi/server.go:109: role:         authn.Manager,
gateway/internal/httpapi/server.go:123: role:         authn.Manager,
gateway/internal/httpapi/server.go:131: role:      authn.Manager,
gateway/internal/httpapi/server.go:137: role:       authn.Customer,
gateway/internal/httpapi/server.go:143: role:       authn.Customer,
gateway/internal/httpapi/server.go:150: role:       authn.Customer,
gateway/internal/httpapi/server.go:157: role:         authn.Customer,
gateway/internal/httpapi/server.go:165: role:       authn.Customer,
gateway/internal/httpapi/server.go:172: role:           authn.Customer,
gateway/internal/httpapi/server.go:181: role:           authn.Customer,
gateway/internal/httpapi/server.go:189: role:        authn.Customer,
gateway/internal/httpapi/server.go:195: role:       authn.Customer,
gateway/internal/httpapi/server.go:201: role:       authn.Customer,
gateway/internal/httpapi/server.go:209: role:       authn.Customer,
gateway/internal/httpapi/server.go:216: role:         authn.Customer,
gateway/cmd/app/main.go:26: verifier, err := authn.FromEnv()
```

## 7. Цепочки interceptor, health, reflection
```
cart/internal/app/app.go:16: "google.golang.org/grpc/health"
cart/internal/app/app.go:17: healthpb "google.golang.org/grpc/health/grpc_health_v1"
cart/internal/app/app.go:74: server := grpc.NewServer()
cart/internal/app/app.go:75: cartpb.RegisterCartServer(server, cart.New(svc, validator))
cart/internal/app/app.go:77: healthSrv := health.NewServer()
cart/internal/app/app.go:78: healthpb.RegisterHealthServer(server, healthSrv)
cart/internal/app/app.go:79: healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
loms/internal/app/app.go:92: server := grpc.NewServer(grpc.ChainUnaryInterceptor(validation))
loms/internal/app/app.go:93: productpb.RegisterProductServiceServer(server, productController)
loms/internal/app/app.go:94: stockspb.RegisterStocksServer(server, stocksController)
loms/internal/app/app.go:95: lomspb.RegisterLomsServer(server, orderController)
notifier/internal/app/app.go:12: "google.golang.org/grpc/health"
notifier/internal/app/app.go:13: healthpb "google.golang.org/grpc/health/grpc_health_v1"
notifier/internal/app/app.go:71: server := grpc.NewServer(grpc.ChainUnaryInterceptor(validation, notificationValidation))
notifier/internal/app/app.go:72: notifierpb.RegisterNotifierServer(server, ctrl)
notifier/internal/app/app.go:74: healthSrv := health.NewServer()
notifier/internal/app/app.go:75: healthpb.RegisterHealthServer(server, healthSrv)
notifier/internal/app/app.go:76: healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
```

## 8. SQL-запросы с user_id (LOMS)
```
loms/sqlc/queries/products.sql:1: -- name: CreateProduct :one
loms/sqlc/queries/products.sql:6: -- name: GetProduct :one
loms/sqlc/queries/products.sql:11: -- name: UpdateProduct :one
loms/sqlc/queries/products.sql:17: -- name: ListProducts :many
loms/sqlc/queries/stocks.sql:1: -- name: GetStock :one
loms/sqlc/queries/stocks.sql:6: -- name: SetStock :exec
loms/sqlc/queries/stocks.sql:11: -- name: CreateReceipt :execrows
loms/sqlc/queries/stocks.sql:16: -- name: GetReceipt :one
loms/sqlc/queries/stocks.sql:21: -- name: MaterializeStock :exec
loms/sqlc/queries/stocks.sql:26: -- name: LockStock :one
loms/sqlc/queries/stocks.sql:32: -- name: UpdateStock :exec
loms/sqlc/queries/stocks.sql:37: -- name: ReserveStock :exec
loms/sqlc/queries/stocks.sql:42: -- name: ReleaseStock :exec
```
