package middleware

import (
	"context"
	"net/http"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/httpx"
	"github.com/alwismt/dokku-control-panel/backend/internal/model"
	"github.com/alwismt/dokku-control-panel/backend/internal/serverctx"
)

type AdminHandler func(http.ResponseWriter, *http.Request, *model.Session)

func Admin(authentication *auth.Service, resolveServer func(context.Context, string) (string, error), h AdminHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hasUsers, err := authentication.HasUsers(r.Context())
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		if !hasUsers {
			httpx.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "setup_required"})
			return
		}
		sess, err := authentication.GetSession(r.Context(), r)
		if err != nil || sess.User.Role != "admin" {
			httpx.WriteJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthenticated"})
			return
		}
		cookieID := httpx.ActiveServerFromRequest(r)
		serverID, _ := resolveServer(r.Context(), cookieID)
		ctx := serverctx.WithServerID(r.Context(), serverID)
		h(w, r.WithContext(ctx), sess)
	}
}
