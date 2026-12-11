package handlers

import (
	"net/http"
	"strings"
	"time"
)

type CookieSettings struct {
	Name     string
	Path     string
	Domain   string
	Secure   bool
	HTTPOnly bool
	SameSite string
}

func (s CookieSettings) refreshCookie(token string, expiresAt, now time.Time) string {
	c := s.base()
	c.Value = token
	c.Expires = expiresAt.UTC()
	c.MaxAge = int(expiresAt.Sub(now).Seconds())
	return c.String()
}

func (s CookieSettings) clearCookie() string {
	c := s.base()
	c.MaxAge = -1
	return c.String()
}

func (s CookieSettings) cookieName() string {
	if s.Name != "" {
		return s.Name
	}
	return defaultRefreshCookieName
}

func (s CookieSettings) base() *http.Cookie {
	return &http.Cookie{
		Name:     s.cookieName(),
		Path:     s.Path,
		Domain:   s.Domain,
		Secure:   s.Secure,
		HttpOnly: s.HTTPOnly,
		SameSite: parseSameSite(s.SameSite),
	}
}

func parseSameSite(v string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}
