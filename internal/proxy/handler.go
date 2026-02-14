package proxy

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/thepsadmin/az-auth-proxy/internal/token"
)

// Handler serves the Azure App Service managed identity token endpoint.
type Handler struct {
	Secret   string
	Provider token.Provider
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresOn   string `json:"expires_on"`
	ExpiresIn   string `json:"expires_in"`
	NotBefore   string `json:"not_before"`
	Resource    string `json:"resource"`
	TokenType   string `json:"token_type"`
}

type errorResponse struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/healthz":
		h.handleHealth(w, r)
	case "/", "/token", "/metadata/identity/oauth2/token":
		h.handleToken(w, r)
	default:
		writeError(w, http.StatusNotFound, "not_found", "unknown path: "+r.URL.Path)
	}
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (h *Handler) handleToken(w http.ResponseWriter, r *http.Request) {
	// Accept both X-IDENTITY-HEADER (2019-08-01) and Secret (2017-09-01).
	secret := r.Header.Get("X-IDENTITY-HEADER")
	if secret == "" {
		secret = r.Header.Get("Secret")
	}
	if secret == "" || secret != h.Secret {
		writeError(w, http.StatusForbidden, "forbidden", "invalid or missing identity header")
		return
	}

	resource := r.URL.Query().Get("resource")
	if resource == "" {
		writeError(w, http.StatusBadRequest, "invalid_request", "missing required query parameter: resource")
		return
	}

	slog.Debug("token request", "resource", resource, "path", r.URL.Path)

	tk, err := h.Provider.GetToken(r.Context(), resource)
	if err != nil {
		slog.Error("token acquisition failed", "resource", resource, "error", err)
		writeError(w, http.StatusInternalServerError, "token_error", err.Error())
		return
	}

	now := time.Now()
	expiresIn := max(int64(time.Until(tk.ExpiresOn).Seconds()), 0)

	resp := tokenResponse{
		AccessToken: tk.AccessToken,
		ExpiresOn:   strconv.FormatInt(tk.ExpiresOn.Unix(), 10),
		ExpiresIn:   strconv.FormatInt(expiresIn, 10),
		NotBefore:   strconv.FormatInt(now.Unix(), 10),
		Resource:    resource,
		TokenType:   "Bearer",
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

func writeError(w http.ResponseWriter, status int, errCode, description string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(errorResponse{
		Error:            errCode,
		ErrorDescription: description,
	})
}

// HealthCheck makes a request to the health endpoint and returns an error if unhealthy.
func HealthCheck(addr string) error {
	resp, err := http.Get(fmt.Sprintf("http://%s/healthz", addr))
	if err != nil {
		return fmt.Errorf("health check request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health check returned status %d", resp.StatusCode)
	}
	return nil
}
