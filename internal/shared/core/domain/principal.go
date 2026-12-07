package domain

import "context"

// Principal — аутентифицированный пользователь текущего запроса.
type Principal struct {
	UserID string
}

type principalContextKey struct{}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)

	return principal, ok
}

// RequirePrincipal возвращает пользователя или ErrUnauthorized, если middleware его не положил.
func RequirePrincipal(ctx context.Context) (Principal, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok || principal.UserID == "" {
		return principal, NewError(ErrUnauthorized, "Войдите в аккаунт")
	}

	return principal, nil
}
