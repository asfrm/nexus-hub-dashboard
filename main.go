package main

import (
	"context"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed index.html
var page []byte
var version = "dev"

func loopback(address string) bool {
	host, port, e := net.SplitHostPort(address)
	n, err := strconv.Atoi(port)
	return e == nil && err == nil && n > 0 && n <= 65535 && net.ParseIP(host).IsLoopback()
}

func dashboard(address string) (http.Handler, error) {
	if !loopback(address) {
		return nil, fmt.Errorf("core must be a loopback IP and port")
	}
	target := &url.URL{Scheme: "http", Host: address}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ResponseHeaderTimeout = 75 * time.Second
	proxy := &httputil.ReverseProxy{Transport: transport, Rewrite: func(p *httputil.ProxyRequest) {
		p.SetURL(target)
		// Keep the browser origin and Host paired for core's WebSocket checks.
		p.Out.Host = p.In.Host
		p.Out.Header.Del("Cookie")
	}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		host, _, _ := net.SplitHostPort(r.Host)
		if host != "localhost" && !net.ParseIP(host).IsLoopback() {
			http.Error(w, "local host required", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "origin denied", http.StatusForbidden)
			return
		}
		path := r.URL.Path
		if path == "/" || path == "/index.html" || path == "/debug.html" {
			if r.Method != "GET" && r.Method != "HEAD" {
				http.Error(w, "GET required", http.StatusMethodNotAllowed)
				return
			}
			// Validate the browser login with core without saving the key in the add-on.
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", target.String()+"/api/health", nil)
			req.Header.Set("Authorization", r.Header.Get("Authorization"))
			req.Header.Set("X-Api-Key", r.Header.Get("X-Api-Key"))
			resp, err := transport.RoundTrip(req)
			if err != nil {
				http.Error(w, "Cannot reach Nexus Hub Core. Start core and reload.", http.StatusBadGateway)
				return
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode == 401 {
				w.Header().Set("WWW-Authenticate", `Basic realm="Nexus"`)
				http.Error(w, "Sign in as nexus with the core API key.", http.StatusUnauthorized)
				return
			}
			if resp.StatusCode != 200 && resp.StatusCode != 503 {
				http.Error(w, "Unexpected core response", http.StatusBadGateway)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(page)
			return
		}
		if path == "/ws" || path == "/server/files/upload" || strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/uploads/thumbnails/") {
			proxy.ServeHTTP(w, r)
			return
		}
		http.NotFound(w, r)
	}), nil
}

func main() {
	addr := flag.String("listen", "127.0.0.1:8088", "local dashboard IP:port")
	core := flag.String("core", "127.0.0.1:8080", "local core IP:port")
	show := flag.Bool("version", false, "print build revision")
	flag.Parse()
	if *show {
		fmt.Println(version)
		return
	}
	if !loopback(*addr) || *addr == *core {
		log.Fatal("use a separate loopback address for the dashboard")
	}
	handler, err := dashboard(*core)
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute, ReadTimeout: 5 * time.Minute}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	log.Printf("Nexus Dashboard %s at http://%s/ (core %s)", version, *addr, *core)
	if err = srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
