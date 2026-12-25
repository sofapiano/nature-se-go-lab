// Package grpcauth реализует транспортную аутентификацию и авторизацию по роли
// для gRPC-серверов магазина. Пакет не знает ни о конкретных сервисах, ни о БД:
// сервис передаёт ему свою матрицу доступа, а пакет применяет её к каждому вызову.
//
// Правило по умолчанию — запрет: метод, отсутствующий в матрице, получает
// PermissionDenied. Новая ручка не может случайно стать публичной.
package grpcauth

// Rule описывает доступ к одному gRPC-методу.
// Поля закрыты: правило можно создать только конструкторами Public или Requires,
// поэтому «публичный и одновременно требующий роль» состояния не существует.
type Rule struct {
	public bool
	role   string
}

// Public разрешает операцию без токена (гость).
// Если токен всё же предъявлен, он обязан быть валидным.
func Public() Rule {
	return Rule{public: true}
}

// Requires разрешает операцию только предъявителю валидного токена с ролью role.
func Requires(role string) Rule {
	return Rule{role: role}
}

// IsPublic сообщает, доступна ли операция без токена.
func (r Rule) IsPublic() bool {
	return r.public
}

// RequiredRole возвращает требуемую роль или пустую строку для публичной операции.
func (r Rule) RequiredRole() string {
	return r.role
}

// Policy — матрица доступа: ключ — полный gRPC-метод /<package>.<Service>/<Method>.
type Policy map[string]Rule

// Methods собирает матрицу для одного сервиса. Имя сервиса берётся из
// сгенерированного ServiceDesc, чтобы не переписывать длинный proto-пакет руками.
func Methods(serviceName string, rules map[string]Rule) Policy {
	policy := make(Policy, len(rules))

	for method, rule := range rules {
		policy["/"+serviceName+"/"+method] = rule
	}

	return policy
}

// Merge объединяет матрицы нескольких сервисов, живущих на одном gRPC-сервере.
func Merge(policies ...Policy) Policy {
	size := 0

	for _, policy := range policies {
		size += len(policy)
	}

	merged := make(Policy, size)

	for _, policy := range policies {
		for method, rule := range policy {
			merged[method] = rule
		}
	}

	return merged
}
