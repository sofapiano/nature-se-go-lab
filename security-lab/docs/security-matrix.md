| Внутренний путь адаптера | FullMethod (хвост после префикса) | Роль | Владение |
|---|---|---|---|
| `/v1/product/list` | `product.v1.ProductService/ListProducts` | **public** | — |
| `/v1/product/info` | `product.v1.ProductService/GetProduct` | **public** | — |
| `/v1/stock/info` | `stocks.v1.Stocks/GetStock` | **public** | — |
| `/v1/product/create` | `product.v1.ProductService/CreateProduct` | `Manager` | — |
| `/v1/product/update` | `product.v1.ProductService/UpdateProduct` | `Manager` | — |
| `/v1/stock/set` | `stocks.v1.Stocks/SetStock` | `Manager` | — |
| `/v1/stock/receive` | `stocks.v1.Stocks/ReceiveStock` | `Manager` | — |
| `/v1/cart/list` | `cart.v1.Cart/ListCart` | `Customer` | `user_id == principal` |
| `/v1/cart/item/add` | `cart.v1.Cart/AddItem` | `Customer` | то же |
| `/v1/cart/item/set` | `cart.v1.Cart/SetItemQuantity` | `Customer` | то же |
| `/v1/cart/item/delete` | `cart.v1.Cart/DeleteItem` | `Customer` | то же |
| `/v1/cart/clear` | `cart.v1.Cart/ClearCart` | `Customer` | то же |
| `/v1/cart/checkout` | `cart.v1.Cart/CheckoutCart` | `Customer` | то же |
| `/v1/order/create` | `loms.v1.Loms/CreateOrder` | `Customer` | `user_id` сверяем |
| `/v1/order/list` | `loms.v1.Loms/ListOrders` | `Customer` | фильтр по `user_id` |
| `/v1/order/info` | `loms.v1.Loms/GetOrder` | `Customer` | `(id, user_id)` |
| `/v1/order/pay` | `loms.v1.Loms/PayOrder` | `Customer` | `(id, user_id)` **до Billing** |
| `/v1/order/cancel` | `loms.v1.Loms/CancelOrder` | `Customer` | `(id, user_id)` **до резерва/outbox** |
| `/v1/notifications/telegram/bind` | `notifier.v1.Notifier/BindTelegram` | `Customer` | `user_id == principal` |
| `/v1/notifications/send` | `notifier.v1.Notifier/SendOrderStatusChangedNotification` | `Ingest` | — (service principal) |
