package demo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// NewWebhookSinkHandler creates an HTTP handler that accepts webhook alert payloads
// and pretty-prints them to out for local demos and video recordings.
// Sensitive headers such as Authorization are redacted before printing.
func NewWebhookSinkHandler(out io.Writer) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		_ = r.Body.Close()

		ts := time.Now().UTC().Format("15:04:05 UTC")
		var formattedBody string
		var pretty bytes.Buffer
		if len(bytes.TrimSpace(body)) > 0 && json.Indent(&pretty, body, "  ", "  ") == nil {
			formattedBody = "  " + pretty.String()
		} else {
			formattedBody = "  " + strings.TrimSpace(string(body))
		}

		mu.Lock()
		fmt.Fprintf(out, "\n┌── [Omerta Demo Webhook Sink] %s ─────────────────────────────\n", ts)
		fmt.Fprintf(out, "│ %s %s\n", r.Method, r.URL.RequestURI())
		for _, hdr := range []string{"Title", "Priority", "Tags", "Content-Type"} {
			if v := strings.TrimSpace(r.Header.Get(hdr)); v != "" {
				fmt.Fprintf(out, "│ %s: %s\n", hdr, v)
			}
		}
		if r.Header.Get("Authorization") != "" {
			fmt.Fprintf(out, "│ Authorization: [REDACTED]\n")
		}
		fmt.Fprintf(out, "├──────────────────────────────────────────────────────────────────────\n")
		if strings.TrimSpace(formattedBody) != "" {
			fmt.Fprintf(out, "%s\n", formattedBody)
		} else {
			fmt.Fprintf(out, "  (empty body)\n")
		}
		fmt.Fprintf(out, "└──────────────────────────────────────────────────────────────────────\n")
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"received","sink":"omerta-demo-webhook-sink"}`))
	})
}

// RunWebhookSink starts a local HTTP webhook receiver on addr until ctx is cancelled.
func RunWebhookSink(ctx context.Context, addr string, out io.Writer) error {
	if strings.TrimSpace(addr) == "" {
		addr = DefaultWebhookSinkAddr
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           NewWebhookSinkHandler(out),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		fmt.Fprintf(out, "Omerta Demo Webhook Sink listening on http://%s\n", addr)
		fmt.Fprintf(out, "Waiting for test/alert payloads (Ctrl+C to stop)...\n")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutCtx)
	case err := <-errCh:
		return err
	}
}
