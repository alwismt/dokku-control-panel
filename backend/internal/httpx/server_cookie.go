package httpx

import (
	"net/http"

	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

const ActiveServerCookie = "dokku-panel-server"

func SetActiveServerCookie(w http.ResponseWriter, id string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name: ActiveServerCookie, Value: id, Path: "/", MaxAge: 60 * 60 * 24 * 365,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secure,
	})
}

func ActiveServerFromRequest(r *http.Request) string {
	c, err := r.Cookie(ActiveServerCookie)
	if err != nil || c.Value == "" {
		return serverctx.LocalServerID
	}
	return c.Value
}
