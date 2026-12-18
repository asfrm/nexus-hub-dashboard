# Nexus Dashboard

An optional local operator interface for Nexus Hub Core. This independent Git project originated from the dashboard in asfrm/nexus-hub-core at af26495. The application embeds its HTML and uses only the Go standard library.

## Start

1. Start Nexus Hub Core with its own API key. The default core endpoint is 127.0.0.1:8080.
2. Run nexus-dashboard.exe on Windows or ./nexus-dashboard on Linux.
3. Visit http://127.0.0.1:8088/ and sign in as **nexus** with the core API key. Use a private browser window on shared machines and close the window when done.

The dashboard validates sign-in against core and forwards authenticated API requests, uploads and WebSocket traffic. It has no separate password database. Anyone with the key has printer control. Both addresses must be loopback IPs. For a different core port use:

```powershell
.\nexus-dashboard.exe -core 127.0.0.1:9090 -listen 127.0.0.1:8088
```

Closing the dashboard does not stop printers, scheduling or the core service. Review bed clearance and job state before using controls. Job recovery and automatic printing are described in the core operations guide.

## Build and test

Use Go 1.26.2 or newer. No core checkout is required.

```powershell
go test ./...
go vet ./...
go build -trimpath -o nexus-dashboard.exe .
```

CI builds a standalone Windows ZIP from this repository. Changes to index.html take effect after rebuilding.
