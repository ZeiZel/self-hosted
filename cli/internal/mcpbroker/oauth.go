package mcpbroker

import (
	"encoding/json"
	"net/http"
	"net/url"
)

func (s *Server) connection(id Identity, audience, target string) *Connection {
	for i := range s.connections {
		c := &s.connections[i]
		if c.Identity == id && c.Audience == audience && (target == "" || c.CredentialTarget == target) {
			return c
		}
	}
	return nil
}
func (s *Server) oauthStart(w http.ResponseWriter, r *http.Request, id Identity, body []byte) {
	var input struct {
		Audience string `json:"audience"`
		Target   string `json:"target"`
	}
	if json.Unmarshal(body, &input) != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	session := header(r.Header, "X-Selfhost-Session")
	if input.Target == "" {
		http.Error(w, "target required", 400)
		return
	}
	connection := s.connection(id, input.Audience, input.Target)
	if connection == nil {
		http.Error(w, "forbidden", 403)
		return
	}
	if _, err := s.broker.Authorize(r.Context(), session, id, input.Audience, "mcp:delegate:"+connection.CredentialTarget); err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	authorizationURL, err := s.oauth.Start(r.Context(), id.Issuer, id.Subject, input.Audience, connection.ProviderAudience, connection.CredentialTarget, connection.ProviderSubject, session)
	if err != nil {
		http.Error(w, "delegation unavailable", 503)
		return
	}
	u, err := url.Parse(authorizationURL)
	if err != nil {
		http.Error(w, "delegation unavailable", 503)
		return
	}
	redirect, err := url.Parse(u.Query().Get("redirect_uri"))
	if err != nil || redirect.Path == "" {
		http.Error(w, "delegation unavailable", 503)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "selfhost_oauth_session", Value: session, Path: redirect.Path, MaxAge: 300, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"authorizationURL": authorizationURL})
}
func (s *Server) oauthCallback(w http.ResponseWriter, r *http.Request, id Identity) {
	q := r.URL.Query()
	if len(q["state"]) != 1 || len(q["code"]) != 1 || len(q.Get("state")) > 512 || len(q.Get("code")) > 8192 {
		http.Error(w, "invalid callback", 400)
		return
	}
	cookie, err := r.Cookie("selfhost_oauth_session")
	if err != nil {
		http.Error(w, "invalid callback", 400)
		return
	}
	session := cookie.Value
	audience, providerAudience, target, err := s.oauth.Lookup(r.Context(), id.Issuer, id.Subject, session, q.Get("state"))
	if err != nil {
		http.Error(w, "invalid callback", 403)
		return
	}
	connection := s.connection(id, audience, target)
	if connection == nil || connection.ProviderAudience != providerAudience {
		http.Error(w, "forbidden", 403)
		return
	}
	if _, err = s.broker.Authorize(r.Context(), session, id, audience, "mcp:delegate:"+target); err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	if err = s.oauth.Complete(r.Context(), id.Issuer, id.Subject, audience, providerAudience, target, connection.ProviderSubject, session, q.Get("state"), q.Get("code")); err != nil {
		http.Error(w, "delegation failed", 502)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "selfhost_oauth_session", Value: "", Path: r.URL.Path, MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}
func (s *Server) oauthRevoke(w http.ResponseWriter, r *http.Request, id Identity, body []byte) {
	var input struct {
		Audience string `json:"audience"`
		Target   string `json:"target"`
	}
	if json.Unmarshal(body, &input) != nil || input.Target == "" {
		http.Error(w, "invalid request", 400)
		return
	}
	session := header(r.Header, "X-Selfhost-Session")
	connection := s.connection(id, input.Audience, input.Target)
	if connection == nil {
		http.Error(w, "forbidden", 403)
		return
	}
	if _, err := s.broker.Authorize(r.Context(), session, id, input.Audience, "mcp:revoke:"+input.Target); err != nil {
		http.Error(w, "forbidden", 403)
		return
	}
	if err := s.oauth.Revoke(r.Context(), id.Issuer, id.Subject, connection.ProviderAudience, input.Target, connection.ProviderSubject); err != nil {
		http.Error(w, "local revocation recorded; provider revocation may require retry", 502)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
