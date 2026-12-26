package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDashboard(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || user != "nexus" || pass != "test-pass" {
			http.Error(w, "denied", http.StatusUnauthorized)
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
		_, _ = w.Write([]byte("ok"))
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

func TestDashboardContract(t *testing.T) {
	fixtures := []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/api/health", `{"ready":true}`, 200},
		{"GET", "/api/queue", `{"jobs":[{"id":7,"blocked":true,"review_reason":"Unsupported plate"}],"more":false}`, 200},
		{"GET", "/api/jobs/recovery", "null", 200},
		{"GET", "/api/clusters", `[{"id":1,"printers":[{"id":2,"printer_type":"MOONRAKER","actions":["stop","estop"]}]}]`, 200},
		{"POST", "/api/printers/control?id=2&action=stop", `{"command_id":3,"printer_id":2,"action":"stop","state":"accepted"}`, 202},
		{"POST", "/api/printers/control?id=2&action=g28", "action unsupported", 422},
		{"GET", "/api/commands/3", `{"command_id":3,"printer_id":2,"action":"stop","state":"submitted"}`, 200},
		{"POST", "/api/printers/ready", "", 204},
	}
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, key, ok := r.BasicAuth()
		if !ok || user != "nexus" || key != "test-pass" {
			w.WriteHeader(401)
			return
		}
		for _, fixture := range fixtures {
			if r.Method == fixture.method && r.URL.RequestURI() == fixture.path {
				w.WriteHeader(fixture.code)
				if fixture.body != "" {
					_, _ = io.WriteString(w, fixture.body)
				}
				return
			}
		}
		http.NotFound(w, r)
	}))
	defer core.Close()
	handler, err := dashboard(strings.TrimPrefix(core.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	for _, fixture := range fixtures {
		t.Run(fixture.method+" "+fixture.path, func(t *testing.T) {
			request := httptest.NewRequest(fixture.method, "http://127.0.0.1:8088"+fixture.path, nil)
			request.SetBasicAuth("nexus", "test-pass")
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != fixture.code || response.Body.String() != fixture.body {
				t.Fatalf("got HTTP %d %q, want HTTP %d %q", response.Code, response.Body, fixture.code, fixture.body)
			}
		})
	}
}

func TestDashboardWebSocketReconnect(t *testing.T) {
	const printerStatus = `{"event_type":"PRINTER_STATUS","payload":{"printer_id":2,"ams_data":null}}`
	const commandResult = `{"event_type":"COMMAND_RESULT","payload":{"command_id":3,"printer_id":2,"action":"stop","state":"submitted"}}`
	events := make(chan string, 2)
	events <- printerStatus
	events <- commandResult

	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, key, auth := r.BasicAuth()
		if !auth || user != "nexus" || key != "test-pass" || r.URL.Path != "/ws" ||
			r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("Cookie") != "" ||
			r.Header.Get("Sec-WebSocket-Key") != "dGhlIHNhbXBsZSBub25jZQ==" {
			http.Error(w, "unexpected handshake", http.StatusBadRequest)
			return
		}
		conn, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close() }()
		defer func() {
			if err := buf.Flush(); err != nil {
				t.Error(err)
			}
		}()
		select {
		case event := <-events:
			// RFC 6455 example key and accept value. Send a single unmasked text frame.
			_, _ = fmt.Fprint(buf, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: s3pPLMBiTxaQ9kYGzzhZRbK+xOo=\r\n\r\n")
			_, _ = buf.Write([]byte{0x81, byte(len(event))})
			_, _ = buf.WriteString(event)
		default:
			t.Error("unexpected WebSocket connection")
		}
	}))
	defer core.Close()
	handler, err := dashboard(strings.TrimPrefix(core.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(handler)
	defer proxy.Close()

	for _, event := range []string{printerStatus, commandResult} {
		addr := strings.TrimPrefix(proxy.URL, "http://")
		conn, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close() }()
		if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest("GET", proxy.URL+"/ws", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth("nexus", "test-pass")
		req.Header.Set("Origin", proxy.URL)
		req.Header.Set("Cookie", "test=1")
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
		req.Header.Set("Sec-WebSocket-Version", "13")
		if err := req.Write(conn); err != nil {
			t.Fatal(err)
		}
		reader := bufio.NewReader(conn)
		response, err := http.ReadResponse(reader, req)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != 101 || response.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
			t.Fatalf("unexpected upgrade response %s", response.Status)
		}
		frame := make([]byte, 2+len(event))
		if _, err := io.ReadFull(reader, frame); err != nil {
			t.Fatal(err)
		}
		if frame[0] != 0x81 || int(frame[1]) != len(event) || string(frame[2:]) != event {
			t.Fatalf("unexpected frame %q, want %q", frame, event)
		}
		if _, err := reader.ReadByte(); err != io.EOF {
			t.Fatalf("expected upstream to close the first connection before reconnecting, got %v", err)
		}
		_ = conn.Close()
	}
}
