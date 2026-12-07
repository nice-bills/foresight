package predict

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNodeHeight(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
		want int64
	}{
		{
			name: "string height",
			body: `{"jsonrpc":"2.0","result":{"sync_info":{"latest_block_height":"1910907"}}}`,
			want: 1910907,
		},
		{
			name: "number height",
			body: `{"jsonrpc":"2.0","result":{"sync_info":{"latest_block_height":42}}}`,
			want: 42,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/status" {
					t.Errorf("path = %s", r.URL.Path)
				}
				w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			got, err := NodeHeight(context.Background(), srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("height = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestNodeHeightRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()
	if _, err := NodeHeight(context.Background(), srv.URL); err == nil {
		t.Fatal("expected an error")
	}
}
