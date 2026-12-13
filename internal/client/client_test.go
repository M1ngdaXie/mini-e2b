package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/M1ngdaXie/mini-e2b/internal/api"
)

func TestClientCreateVms(t *testing.T) {
	var gotmethod, gotUrl string
	var got api.CreateVmReq
	fakeserver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUrl = r.URL.Path
		gotmethod = r.Method
		json.NewDecoder(r.Body).Decode(&got)
		w.Write([]byte(`{"id":"abc"}`))
	}))
	defer fakeserver.Close()
	client := New(fakeserver.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	id, err := client.Create(ctx, 20)
	if got.TTL != 20 {
		t.Fatalf("wrong ttl, got %d want %d", got.TTL, 20)
	}
	if got.SnapshotId != "" {
		t.Fatalf("wrong snapshotid, got %s want %s", got.SnapshotId, "")
	}
	if err != nil {
		t.Fatalf("create function:%v", err)
	}
	if id != "abc" {
		t.Fatalf("want %s, got %s", "abc", id)
	}
	if gotUrl != "/vms" {
		t.Fatalf("wrong url, want %s, got %s", "/vms", gotUrl)
	}
	if gotmethod != http.MethodPost {
		t.Fatalf("wrong method want %s, got %s", http.MethodPost, gotmethod)
	}
}

func TestListVms(t *testing.T) {
	var gotmethod, gotUrl string
	fakeserver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUrl = r.URL.Path
		gotmethod = r.Method
		w.Write([]byte(`[{"id": "vm-1", "state": "running"}]`))
	}))
	defer fakeserver.Close()
	client := New(fakeserver.URL)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resp, err := client.List(ctx)
	if err != nil {
		t.Fatalf("list function:%v", err)
	}

	if len(resp) != 1 {
		t.Fatalf("wrong size of list want %d, got %d", 1, len(resp))
	}
	if gotUrl != "/vms" {
		t.Fatalf("wrong url, want %s, got %s", "/vms", gotUrl)
	}
	if gotmethod != http.MethodGet {
		t.Fatalf("wrong method want %s, got %s", http.MethodGet, gotmethod)
	}
}

func TestResolve(t *testing.T) {
	fakeserver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"id":"abc111"},{"id":"abc222"},{"id":"def333"}]`))
	}))
	defer fakeserver.Close()
	client := New(fakeserver.URL)
	tests := []struct {
		name    string
		prefix  string
		want    string
		wantErr bool
	}{
		{"unique prefix", "def", "def333", false}, // 只匹配 1 个 → 成功
		{"full id", "abc111", "abc111", false},    // 完整 id 也是前缀 → 成功
		{"ambiguous", "abc", "", true},            // 匹配 2 个 → 报错
		{"no match", "xyz", "", true},             // 匹配 0 个 → 报错
		{"empty", "", "", true},                   // 空串匹配全部 → 应该报错
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := client.Resolve(context.Background(), tt.prefix)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
