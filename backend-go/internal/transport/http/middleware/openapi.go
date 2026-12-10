package middleware

import (
	"backend-go/internal/domain"
	"fmt"
	"regexp"

	"github.com/getkin/kin-openapi/openapi3"
)

const (
	bearerScheme  = "BearerAuth"
	rolesExtField = "x-roles"
)

// Access — требования операции к вызывающему.
type Access struct {
	RequireBearer bool              // нужен валидный access JWT
	Roles         []domain.UserRole // допустимые роли; пусто — любая аутентифицированная
}

// AccessPolicy — требования по ключу "METHOD /gin/route/:param".
// Строится из OpenAPI-контракта: схема безопасности операции и расширение x-roles,
// поэтому новые эндпоинты получают защиту без правок в коде.
type AccessPolicy map[string]Access

var pathParamPattern = regexp.MustCompile(`\{([^}/]+)\}`)

// NewAccessPolicy строит политику доступа по спецификации.
func NewAccessPolicy(spec *openapi3.T) (AccessPolicy, error) {
	policy := make(AccessPolicy)
	for path, item := range spec.Paths.Map() {
		route := pathParamPattern.ReplaceAllString(path, ":$1")
		for method, op := range item.Operations() {
			access, err := operationAccess(spec, op)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", method, path, err)
			}
			policy[routeKey(method, route)] = access
		}
	}
	return policy, nil
}

// Lookup возвращает требования для маршрута gin (c.FullPath()).
func (p AccessPolicy) Lookup(method, route string) (Access, bool) {
	a, ok := p[routeKey(method, route)]
	return a, ok
}

func routeKey(method, route string) string { return method + " " + route }

func operationAccess(spec *openapi3.T, op *openapi3.Operation) (Access, error) {
	security := spec.Security
	if op.Security != nil {
		security = *op.Security
	}
	var access Access
	for _, requirement := range security {
		if _, ok := requirement[bearerScheme]; ok {
			access.RequireBearer = true
		}
	}

	raw, ok := op.Extensions[rolesExtField]
	if !ok {
		return access, nil
	}
	list, ok := raw.([]any)
	if !ok {
		return Access{}, fmt.Errorf("%s must be a list", rolesExtField)
	}
	for _, item := range list {
		name, _ := item.(string)
		role := domain.UserRole(name)
		if !role.Valid() {
			return Access{}, fmt.Errorf("unknown role %v in %s", item, rolesExtField)
		}
		access.Roles = append(access.Roles, role)
	}
	return access, nil
}
