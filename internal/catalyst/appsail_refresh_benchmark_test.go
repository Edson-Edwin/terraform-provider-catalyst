// SPDX-License-Identifier: MPL-2.0
package catalyst

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const appSailRefreshMetadata = `{"status":"success","data":{"id":"123","name":"example","stack":"java25","deployment_type":"javase","url":"https://example.invalid","configuration":{"memory":256,"startup_command":"java -jar website.jar","port":9000,"catalyst_auth":true,"login_redirect":"/home","environment":{"variables":{"MODE":"test"}}}}}`

// BenchmarkAppSailRefreshUnchanged measures local refresh processing with an
// unchanged 1 MiB artifact. A fake transport and stubbed waits remove cloud
// latency. The explicit call counters capture network work and scheduled waits.
func BenchmarkAppSailRefreshUnchanged(b *testing.B) {
	artifact := "PK\x03\x04" + strings.Repeat("x", (1<<20)-4)
	digest := sha256.Sum256([]byte(artifact))
	wantHash := hex.EncodeToString(digest[:])
	reads, downloads, waits := 0, 0, 0
	client, err := New(Config{AccessToken: "test"}, &http.Client{Transport: retryTransport(func(req *http.Request) (*http.Response, error) {
		body := appSailRefreshMetadata
		if strings.HasSuffix(req.URL.Path, "/download") {
			downloads++
			body = artifact
		} else {
			reads++
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})})
	if err != nil {
		b.Fatal(err)
	}
	client.wait = func(ctx context.Context, _ time.Duration) error {
		waits++
		return ctx.Err()
	}
	saved, err := client.GetAppSailDeployment(b.Context(), "456", "123")
	if err != nil {
		b.Fatal(err)
	}
	reads = 0
	b.ReportAllocs()
	for b.Loop() {
		got, hash, err := client.ReadStableAppSailDeployment(b.Context(), "456", "123", saved, wantHash)
		if err != nil || got == nil || hash != wantHash {
			b.Fatalf("refresh failed: %v", err)
		}
	}
	b.ReportMetric(float64(reads+downloads)/float64(b.N), "http_calls/op")
	b.ReportMetric(float64(downloads)/float64(b.N), "downloads/op")
	b.ReportMetric(float64(waits)/float64(b.N), "waits/op")
	b.ReportMetric(float64(downloads*len(artifact))/float64(b.N), "artifact_bytes/op")
}
