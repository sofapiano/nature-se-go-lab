package obs

import (
	"strings"

	"github.com/segmentio/kafka-go"
	"go.opentelemetry.io/otel/propagation"
)

// KafkaCarrier реализует propagation.TextMapCarrier поверх []kafka.Header.
// Используется для Inject (при публикации) и Extract (при приёме) W3C traceparent.
//
// Принципы:
//   - бизнес-payload (orderEvent из 5 полей) не трогаем — дедупликация работает как раньше;
//   - ключи сравниваем case-insensitive, потому что пропагатор пишет "traceparent"
//     в нижнем регистре, а Kafka headers часто нормализуют к Camel-регистру;
//   - пустые и битые значения не приводят к панике: Extract просто оставит контекст
//     без span, и начнётся новый корневой трейс
type KafkaCarrier struct {
	Headers *[]kafka.Header
}

// Verify interface compliance.
var _ propagation.TextMapCarrier = KafkaCarrier{}

// Get возвращает значение по ключу или "".
func (c KafkaCarrier) Get(key string) string {
	if c.Headers == nil {
		return ""
	}
	for _, h := range *c.Headers {
		if strings.EqualFold(h.Key, key) {
			return string(h.Value)
		}
	}
	return ""
}

// Set добавляет новый header или перезаписывает существующий с тем же ключом.
func (c KafkaCarrier) Set(key, value string) {
	if c.Headers == nil {
		return
	}
	for i, h := range *c.Headers {
		if strings.EqualFold(h.Key, key) {
			(*c.Headers)[i].Value = []byte(value)
			return
		}
	}
	*c.Headers = append(*c.Headers, kafka.Header{Key: key, Value: []byte(value)})
}

// Keys возвращает список всех ключей. Нужен для debugging-пропагаторов.
func (c KafkaCarrier) Keys() []string {
	if c.Headers == nil {
		return nil
	}
	out := make([]string, 0, len(*c.Headers))
	for _, h := range *c.Headers {
		out = append(out, h.Key)
	}
	return out
}
