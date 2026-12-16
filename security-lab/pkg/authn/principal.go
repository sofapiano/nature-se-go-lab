package authn

type Principal struct {
    Issuer  string   // iss
    Subject string   // sub — внешняя identity вместе с Issuer
    UserID  string   // внутренний UUIDv7 из claim app_user_id; "" у технической учётки
    Roles   []string // realm_access.roles
    Service bool     // техническая учётная запись (client credentials)
}

func (p Principal) HasRole(role string) bool {
    for _, r := range p.Roles {
        if r == role { return true }
    }
    return false
}