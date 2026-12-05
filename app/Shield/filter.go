package shield

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"goigniter/system"
)

type principalContextKey struct{}

type Principal struct {
	UserID             int64
	Scopes             []string
	TokenAuthenticated bool
}

type AuthFilter struct {
	Service *Service
}

func (filter AuthFilter) Before(requestContext *system.RequestContext) bool {
	if filter.Service == nil {
		http.Error(requestContext.Writer, "Authentication service unavailable", http.StatusServiceUnavailable)
		return false
	}
	sessions := system.DefaultServerSessions()
	userIDValue, exists, err := sessions.Get(requestContext.Request, "user_id")
	if err != nil {
		http.Error(requestContext.Writer, "Authentication service unavailable", http.StatusServiceUnavailable)
		return false
	}
	if exists {
		userID, err := strconv.ParseInt(userIDValue, 10, 64)
		if err != nil || userID < 1 {
			writeUnauthorized(requestContext.Writer)
			return false
		}
		setPrincipal(requestContext, Principal{UserID: userID})
		return true
	}

	authorization := strings.TrimSpace(requestContext.Request.Header.Get("Authorization"))
	scheme, token, found := strings.Cut(authorization, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		writeUnauthorized(requestContext.Writer)
		return false
	}
	user, scopes, err := filter.Service.AuthenticateAccessToken(strings.TrimSpace(token))
	if err != nil {
		if err == ErrInvalidToken {
			writeUnauthorized(requestContext.Writer)
		} else {
			http.Error(requestContext.Writer, "Authentication service unavailable", http.StatusServiceUnavailable)
		}
		return false
	}
	setPrincipal(requestContext, Principal{UserID: user.ID, Scopes: scopes, TokenAuthenticated: true})
	return true
}

func (AuthFilter) After(*system.RequestContext) {}

type PermissionFilter struct {
	Service    *Service
	Permission string
}

type GroupFilter struct {
	Service *Service
	Group   string
}

func (filter GroupFilter) Before(requestContext *system.RequestContext) bool {
	principal, exists := PrincipalFromRequest(requestContext.Request)
	if !exists {
		writeUnauthorized(requestContext.Writer)
		return false
	}
	if filter.Service == nil {
		http.Error(requestContext.Writer, "Authorization service unavailable", http.StatusServiceUnavailable)
		return false
	}
	allowed, err := filter.Service.HasGroup(principal.UserID, filter.Group)
	if err != nil {
		http.Error(requestContext.Writer, "Authorization service unavailable", http.StatusServiceUnavailable)
		return false
	}
	if !allowed {
		http.Error(requestContext.Writer, "Forbidden", http.StatusForbidden)
		return false
	}
	return true
}

func (GroupFilter) After(*system.RequestContext) {}

func (filter PermissionFilter) Before(requestContext *system.RequestContext) bool {
	principal, exists := PrincipalFromRequest(requestContext.Request)
	if !exists {
		writeUnauthorized(requestContext.Writer)
		return false
	}
	if filter.Service == nil {
		http.Error(requestContext.Writer, "Authorization service unavailable", http.StatusServiceUnavailable)
		return false
	}
	if principal.TokenAuthenticated && !contains(principal.Scopes, filter.Permission) {
		http.Error(requestContext.Writer, "Forbidden", http.StatusForbidden)
		return false
	}
	allowed, err := filter.Service.HasPermission(principal.UserID, filter.Permission)
	if err != nil {
		http.Error(requestContext.Writer, "Authorization service unavailable", http.StatusServiceUnavailable)
		return false
	}
	if !allowed {
		http.Error(requestContext.Writer, "Forbidden", http.StatusForbidden)
		return false
	}
	return true
}

func (PermissionFilter) After(*system.RequestContext) {}

func PrincipalFromRequest(request *http.Request) (Principal, bool) {
	principal, ok := request.Context().Value(principalContextKey{}).(Principal)
	return principal, ok
}

func UserIDFromRequest(request *http.Request) (int64, bool) {
	principal, ok := PrincipalFromRequest(request)
	return principal.UserID, ok
}

func setPrincipal(requestContext *system.RequestContext, principal Principal) {
	requestContext.Request = requestContext.Request.WithContext(
		context.WithValue(requestContext.Request.Context(), principalContextKey{}, principal),
	)
}

func writeUnauthorized(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusUnauthorized)
	_, _ = writer.Write([]byte(`{"error":"Unauthorized"}`))
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
