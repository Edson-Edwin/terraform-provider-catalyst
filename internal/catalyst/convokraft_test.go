// SPDX-License-Identifier: MPL-2.0
package catalyst

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSmartTrainMaterialConcurrentCreate(t *testing.T) {
	const materialURL = "https://example.com/guide"
	var mu sync.Mutex
	posts := 0
	client := testClient(t, Config{AccessToken: "fixture", OrganizationID: "321"}, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPost:
			posts++
			writeResponse(t, w, `{"status":"SUCCESS","code":"SUCCESS","info":{"files":[{"id":"55","url":"https://example.com/guide/"}]}}`)
		case http.MethodGet:
			if posts == 0 {
				writeResponse(t, w, `{"rag_training_data":[]}`)
				return
			}
			writeResponse(t, w, `{"rag_training_data":[{"id":"55","url":"https://example.com/guide/","title":"Guide","source":"URL"}]}`)
		default:
			t.Error("unexpected SmartTrain method")
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := client.CreateSmartTrainMaterial(t.Context(), "123", "456", materialURL, "Guide")
			results <- err
		}()
	}
	close(start)
	accepted := 0
	for range 2 {
		switch err := <-results; {
		case err == nil:
			accepted++
		case strings.Contains(err.Error(), "already uses this URL"):
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if accepted != 1 || posts != 1 {
		t.Fatalf("duplicate material creation: %d accepted operations, %d writes", accepted, posts)
	}
}

func TestSmartTrainMaterialUnconfirmedCreateDoesNotReplay(t *testing.T) {
	const materialURL = "https://example.com/guide"
	var posts atomic.Int32
	var visible atomic.Bool
	client := testClient(t, Config{AccessToken: "fixture", OrganizationID: "321"}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			posts.Add(1)
			writeResponse(t, w, `{"status":"SUCCESS","code":"SUCCESS","info":{"files":[{"id":"55","url":"https://example.com/guide/"}]}}`)
		case http.MethodGet:
			if visible.Load() {
				writeResponse(t, w, `{"rag_training_data":[{"id":"55","url":"https://example.com/guide/","title":"Guide","source":"URL"}]}`)
				return
			}
			writeResponse(t, w, `{"rag_training_data":[]}`)
		default:
			t.Error("unexpected SmartTrain method")
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	client.wait = func(context.Context, time.Duration) error { return context.DeadlineExceeded }
	first, err := client.CreateSmartTrainMaterial(t.Context(), "123", "456", materialURL, "Guide")
	if err == nil || first == nil || first.ID != "55" {
		t.Fatal("partial creation lost the confirmed identity")
	}
	second, err := client.CreateSmartTrainMaterial(t.Context(), "123", "456", materialURL+"/", "Guide")
	if err == nil || second != nil || posts.Load() != 1 {
		t.Fatalf("unconfirmed registration was replayed: %d POSTs, second ID retained: %t", posts.Load(), second != nil)
	}
	visible.Store(true)
	if item, err := client.GetSmartTrainMaterial(t.Context(), "123", "456", "55"); err != nil || item.ID != "55" {
		t.Fatal("could not reconcile exact identity")
	}
	if _, err := client.CreateSmartTrainMaterial(t.Context(), "123", "456", materialURL, "Guide"); err == nil || posts.Load() != 1 {
		t.Fatal("existing material was registered again")
	}
	visible.Store(false)
	if item, err := client.CreateSmartTrainMaterial(t.Context(), "123", "456", materialURL, "Guide"); err == nil || item == nil || posts.Load() != 2 {
		t.Fatal("confirmed registration prevented recreation after external deletion")
	}
}

func TestSmartTrainMaterialUsesIndependentWriteGate(t *testing.T) {
	var created atomic.Bool
	client := testClient(t, Config{AccessToken: "fixture", OrganizationID: "321"}, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			created.Store(true)
			writeResponse(t, w, `{"status":"SUCCESS","code":"SUCCESS","info":{"files":[{"id":"55","url":"https://example.com/guide"}]}}`)
		case http.MethodGet:
			if created.Load() {
				writeResponse(t, w, `{"rag_training_data":[{"id":"55","url":"https://example.com/guide","title":"Guide","source":"URL"}]}`)
				return
			}
			writeResponse(t, w, `{"rag_training_data":[]}`)
		default:
			t.Error("unexpected SmartTrain method")
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
	client.deploymentWrites <- struct{}{}
	defer func() { <-client.deploymentWrites }()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	item, err := client.CreateSmartTrainMaterial(ctx, "123", "456", "https://example.com/guide", "Guide")
	if err != nil || item == nil || item.ID != "55" {
		t.Fatalf("independent deployment blocked SmartTrain registration: %v", err)
	}
}
