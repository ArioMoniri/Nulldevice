package mcp

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/ArioMoniri/Nulldevice/internal/client"
)

// HTTPHandler serves MCP over HTTP ("streamable HTTP" without streams):
// one JSON-RPC message per POST, answered with one JSON body. The caller's
// bearer token is the same account token the API takes, so a harness needs
// only a URL and a token. apiURL is where this same server's API listens;
// the tools call it with the caller's token, so every rule of the API
// (ownership, limits, billing) applies unchanged. Put it behind
// server.Guard, so that a caller without a valid token is turned away
// before its message is read.
func HTTPHandler(apiURL string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			// No server-to-client stream is offered.
			w.Header().Set("Allow", "POST")
			http.Error(w, "use POST", http.StatusMethodNotAllowed)
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || token == "" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="nulldevice"`)
			http.Error(w, "send the account token as a bearer token", http.StatusUnauthorized)
			return
		}
		if v := r.Header.Get("MCP-Protocol-Version"); v != "" && v != statelessVersion && v != protocolVersion && v >= protocolVersion {
			http.Error(w, "unsupported MCP-Protocol-Version; supported: "+strings.Join(supportedVersions, ", "), http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
		if err != nil {
			http.Error(w, "the message is too large", http.StatusRequestEntityTooLarge)
			return
		}
		// One message per request; a newline inside would be a second one.
		if bytes.IndexByte(body, '\n') >= 0 {
			body = bytes.ReplaceAll(body, []byte("\n"), []byte(" "))
		}
		body = bytes.TrimSpace(body)
		if len(body) > 0 && body[0] == '[' {
			http.Error(w, "send one message per request, not a batch", http.StatusBadRequest)
			return
		}
		var out bytes.Buffer
		if err := Serve(r.Context(), client.New(apiURL, token), bytes.NewReader(append(body, '\n')), &out); err != nil {
			http.Error(w, "the message could not be handled", http.StatusBadRequest)
			return
		}
		if out.Len() == 0 { // a notification
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(out.Bytes())
	})
}
