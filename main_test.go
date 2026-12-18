package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDashboard(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "nexus" || pass != "test-pass" {
			http.Error(w, "denied", 401)
			return
		}
		if r.Header.Get("Cookie") != "" {
			t.Error("cookie forwarded")
		}
		if r.URL.Path == "/api/sample" {
			b, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || string(b) != "sample" || r.URL.Query().Get("id") != "1" || r.Header.Get("Origin") != "http://"+r.Host {
				t.Error("request changed")
			}
		}
		w.Write([]byte("ok"))
	}))
	defer core.Close()
	h, e := dashboard(strings.TrimPrefix(core.URL, "http://"))
	if e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		path, method, origin string
		auth                 bool
		want                 int
	}{
		{"/", "GET", "", false, 401}, {"/", "GET", "", true, 200}, {"/api/sample?id=1", "POST", "http://127.0.0.1:8088", true, 200}, {"/ws", "GET", "http://other.invalid", true, 403}, {"/private", "GET", "", true, 404},
	} {
		r := httptest.NewRequest(test.method, "http://127.0.0.1:8088"+test.path, strings.NewReader("sample"))
		if test.auth {
			r.SetBasicAuth("nexus", "test-pass")
		}
		r.Header.Set("Origin", test.origin)
		r.Header.Set("Cookie", "test=1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.want {
			t.Fatal(test, w.Code)
		}
		if test.path == "/" && test.auth && !strings.Contains(w.Body.String(), "Nexus Dashboard") {
			t.Fatal("missing UI")
		}
	}
}
func TestTargets(t *testing.T) {
	for _, s := range []string{"0.0.0.0:8080", "example.org:8080", "127.0.0.1:0", "127.0.0.1:99999", "127.0.0.1:8080/path"} {
		if _, e := dashboard(s); e == nil {
			t.Fatal(s)
		}
	}
}
