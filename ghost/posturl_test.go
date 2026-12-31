package ghost

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/front-matter/commonmeta/inveniordm"
)

func TestGetPostURL(t *testing.T) {
	const doi = "https://doi.org/10.53731/abc12-def34"
	testCases := []struct {
		name    string
		hits    string
		record  string
		want    string
		wantErr string
	}{
		{name: "found", hits: `{"hits":{"total":1,"hits":[{"id":"abc"}]}}`,
			record: `{"id":"abc","metadata":{"identifiers":[{"identifier":"g1","scheme":"guid"},{"identifier":"https://example.org/posts/hello/","scheme":"url"}]}}`,
			want:   "https://example.org/posts/hello/"},
		{name: "no record", hits: `{"hits":{"total":0,"hits":[]}}`, wantErr: "no record found"},
		{name: "no url", hits: `{"hits":{"total":1,"hits":[{"id":"abc"}]}}`, record: `{"id":"abc","metadata":{"title":"Hello"}}`, wantErr: "no url found"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/records":
					fmt.Fprint(w, tc.hits)
				case "/api/records/abc":
					fmt.Fprint(w, tc.record)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			// the InvenioRDM client uses the default HTTP client
			transport := http.DefaultClient.Transport
			http.DefaultClient.Transport = server.Client().Transport
			defer func() { http.DefaultClient.Transport = transport }()

			got, err := getPostURL(doi, inveniordm.NewClient(nil, server.Listener.Addr().String()))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("want error %q, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("want %q, got %q, error %v", tc.want, got, err)
			}
		})
	}
}
