package admin

import (
	"net"
	"net/http"
	"strings"
)

const csp = "default-src 'self'; script-src 'self'; img-src 'self' data:; style-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

var allowedHosts = map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}

func hostAllowed(hostport string) bool {
	h := hostport
	if sh, _, err := net.SplitHostPort(hostport); err == nil {
		h = sh
	} else if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	return allowedHosts[strings.ToLower(h)]
}

func securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
}

func isMutation(m string) bool {
	return m == http.MethodPost || m == http.MethodDelete || m == http.MethodPut || m == http.MethodPatch
}

// originOK exige Origin igual ao esperado (http://<Host> já validado).
func originOK(r *http.Request) bool {
	return r.Header.Get("Origin") == "http://"+r.Host
}

func jsonOK(r *http.Request) bool {
	ct := r.Header.Get("Content-Type")
	if i := strings.IndexByte(ct, ';'); i >= 0 {
		ct = ct[:i]
	}
	return strings.EqualFold(strings.TrimSpace(ct), "application/json")
}

// guard aplica cabeçalhos, validação de Host e, em mutações, Origin e JSON.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		securityHeaders(w)
		if !hostAllowed(r.Host) {
			http.Error(w, "host não permitido", http.StatusForbidden)
			return
		}
		if isMutation(r.Method) {
			if !originOK(r) {
				http.Error(w, "origem não permitida", http.StatusForbidden)
				return
			}
			if !jsonOK(r) {
				http.Error(w, "Content-Type deve ser application/json", http.StatusUnsupportedMediaType)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
