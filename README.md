# Nexus Dashboard

An optional local operator interface for Nexus Hub Core. This independent Git project originated from the dashboard in asfrm/nexus-hub-core at 4a073c3. The application embeds its HTML and uses only the Go standard library.

> AI Generated.

## Start

1. Start Nexus Hub Core with its own API key. The default core endpoint is 127.0.0.1:8080.
2. Run nexus-dashboard.exe on Windows or ./nexus-dashboard on Linux.
3. Visit http://127.0.0.1:8088/ and sign in as **nexus** with the core API key. Use a private browser window on shared machines and close the window when done.

The dashboard validates sign-in against core and forwards authenticated API requests, uploads and WebSocket traffic. It has no separate password database. Anyone with the key has printer control. Both addresses must be loopback IPs. For a different core port use:

```powershell
.\nexus-dashboard.exe -core 127.0.0.1:9090 -listen 127.0.0.1:8088
```

Closing the dashboard does not stop printers, scheduling or the core service. Review bed clearance and job state before using controls. Job recovery and automatic printing are described in the core operations guide.

## Live queue

The queue refreshes every 15 seconds while visible and after successful changes. It shows up to 50 jobs, with uncertain starts first. Choose History to see transitions in the response panel. Older core versions without GET /api/queue can still use the individual job controls.

The live log retains 300 entries. Unexpected WebSocket disconnects retry with a delay of up to 30 seconds. Disconnect stops retries until Connect is selected.

## Operator controls

Use a Core version that returns printer actions with `/api/clusters`. Commands appear as accepted until a result arrives by WebSocket or authenticated lookup. Submitted means the command was sent. Check the printer before repeating an operation whose outcome is unknown.

Bambu assignments require a deliberate choice of an external spool or one occupied AMS tray. Disconnecting clears the selection. Tray reports expire after 15 seconds. Automatic Bambu dispatch requires a fresh bed check and explicit external spool confirmation. A blocked job requires a corrected upload.

## Build and test

Use Go 1.26.2 or newer. No core checkout is required.

```powershell
go test ./...
go vet ./...
go build -trimpath -o nexus-dashboard.exe .
```

CI builds a standalone Windows ZIP from this repository. Changes to index.html take effect after rebuilding.
