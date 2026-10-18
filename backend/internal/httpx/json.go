package httpx

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/alwismt/dokku-control-panel/backend/internal/auth"
	"github.com/alwismt/dokku-control-panel/backend/internal/dokku"
	"github.com/alwismt/dokku-control-panel/backend/internal/security"
)

func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Body == nil {
		WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "missing body"})
		return false
	}
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(v); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json"})
		return false
	}
	return true
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	method, path, ip := "", "", ""
	if r != nil {
		method, path, ip = r.Method, r.URL.Path, auth.ClientIP(r)
	}
	if he, ok := err.(*security.HTTPError); ok {
		msg := security.SafeErrorMessage(he, "Request failed")
		log.Printf("api error method=%s path=%s status=%d ip=%s err=%s", method, path, he.Status, ip, msg)
		WriteJSON(w, he.Status, map[string]any{"success": false, "message": msg, "error": msg})
		return
	}
	if de, ok := err.(*dokku.Error); ok {
		status := dokku.HTTPStatus(err)
		msg := security.SafeErrorMessage(de, "Operation failed")
		log.Printf("api error method=%s path=%s status=%d ip=%s code=%s err=%s", method, path, status, ip, de.Code, msg)
		WriteJSON(w, status, map[string]any{"success": false, "message": msg, "error": msg, "code": de.Code})
		return
	}
	msg := security.SafeErrorMessage(err, "Something went wrong")
	log.Printf("api error method=%s path=%s status=%d ip=%s err=%s", method, path, http.StatusInternalServerError, ip, msg)
	WriteJSON(w, http.StatusInternalServerError, map[string]any{"success": false, "message": msg})
}
