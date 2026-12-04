package argocd

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const list = `{"metadata":{},"items":[
 {"metadata":{"name":"app-prod"},"spec":{"source":{"repoURL":"https://github.com/Acme/k8s-config.git","path":"apps/app/overlays/prod/"}},
  "status":{"sync":{"status":"Synced","revision":"abc"},"health":{"status":"Healthy"}}},
 {"metadata":{"name":"app-stage"},"spec":{"sources":[{"repoURL":"https://charts.example.org","chart":"x"},{"repoURL":"git@github.com:acme/k8s-config","path":"apps/app/overlays/stage"}]},
  "status":{"sync":{"status":"OutOfSync","revisions":["1.2.3","def"]},"health":{"status":"<b>odd</b>"}}}
]}`

// The list is read with one GET that carries the token, an application is
// found by its repository and path whatever the address's form, and a
// word the server says that this package doesn't know reads Unknown.
func TestApps(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method != http.MethodGet:
			t.Errorf("%s %s: this client only reads", r.Method, r.URL)
			w.WriteHeader(http.StatusMethodNotAllowed)
		case r.Header.Get("Authorization") != "Bearer tok":
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/api/v1/applications":
			_, _ = w.Write([]byte(list))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	apps, err := Apps(t.Context(), srv.Client(), srv.URL, "tok")
	if err != nil || len(apps) != 2 {
		t.Fatalf("Apps = %+v, %v", apps, err)
	}
	prod, ok := For(apps, "git@github.com:acme/k8s-config.git", "apps/app/overlays/prod")
	if !ok || prod.Name != "app-prod" || prod.Sync != "Synced" || prod.Health != "Healthy" || prod.Revision != "abc" {
		t.Errorf("prod = %+v, %v", prod, ok)
	}
	stage, ok := For(apps, "ssh://git@github.com/acme/k8s-config.git", "apps/app/overlays/stage")
	if !ok || stage.Name != "app-stage" || stage.Sync != "OutOfSync" || stage.Health != "Unknown" {
		t.Errorf("stage = %+v, %v", stage, ok)
	}
	if _, ok := For(apps, "git@github.com:acme/other.git", "apps/app/overlays/prod"); ok {
		t.Error("another repository's application was found")
	}
	if _, err := Apps(t.Context(), srv.Client(), srv.URL, "wrong"); err == nil {
		t.Error("a refused token read the list")
	}
}

// The token goes to https, or to this machine: nowhere else.
func TestCheckURL(t *testing.T) {
	t.Parallel()
	for server, ok := range map[string]bool{
		"https://argocd.example.org":      true,
		"https://argocd.example.org/argo": true,
		"http://localhost:8080":           true,
		"http://127.0.0.1:8080":           true,
		"http://argocd.example.org":       false,
		"https://user:pw@argocd.example":  false,
		"https://argocd.example.org?x=1":  false,
		"argocd.example.org":              false,
		"":                                false,
	} {
		if err := CheckURL(server); (err == nil) != ok {
			t.Errorf("CheckURL(%q) = %v, want ok %v", server, err, ok)
		}
	}
}
