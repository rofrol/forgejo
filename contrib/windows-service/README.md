# Windows service wrapper

`service-wrapper` runs a console program as a Windows service. It is meant for this fork's Forgejo, and works for any program that stops on Ctrl+Break (for Node.js that is the `SIGBREAK` signal).

The wrapper:

- starts the program in its own process group, with the environment from the configuration file,
- sends Ctrl+Break on service stop and on system shutdown, and kills the program after `stopTimeoutSeconds`,
- reports a failure when the program ends by itself, so Windows restarts it (after 5 s, 15 s, then every minute),
- puts the program and its children in a job object, so nothing is left behind,
- appends the program's output to `log`, keeping one previous file of 10 MB as `<log>.1` (moved at service start).

## Install Forgejo

Build as your own user:

```powershell
cd contrib\windows-service; go build -trimpath -o service-wrapper.exe .
```

Then, in a PowerShell started as administrator:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File C:\Users\<you>\Projects\forgejo-fork\contrib\windows-service\install-forgejo.ps1
```

It expects `C:\forgejo` with `bin\forgejo.exe`, `conf\app.ini`, `data` and `log` (see `-Root`, `-ForgejoExe`), and:

1. stops the running Forgejo (the service, or a process started by hand with the same `app.ini`),
2. copies `forgejo.exe` and the wrapper to `C:\Program Files\Forgejo`, which only administrators can write, and writes `forgejo.json` there,
3. registers the service `forgejo`: automatic start, account `NT SERVICE\forgejo`, restart on failure,
4. grants that account Modify on `data` and `log`, Read on `conf\app.ini`; removes inherited access from `log`,
5. starts the service and waits for `/api/healthz`.

Run it again after building a new `forgejo.exe` or wrapper to update. `uninstall-service.ps1` removes the service and leaves the files.

Forgejo rewrites its Git hooks at start, so they follow the program to its new path. A shutdown can also be requested with `forgejo manager shutdown`, but the service then counts it as a failure and starts Forgejo again; use `Stop-Service forgejo`.

## Another service

Copy `service-wrapper.exe` to a folder only administrators can write, add a configuration file such as:

```json
{
  "name": "agent-dashboard",
  "displayName": "Agent dashboard",
  "command": "C:\\Program Files\\nodejs\\node.exe",
  "args": ["C:\\Program Files\\AgentDashboard\\server.js"],
  "env": {},
  "log": "C:\\agent-dashboard\\log\\service.log",
  "stopTimeoutSeconds": 15
}
```

and run `service-wrapper.exe install -config <file>` as administrator. The service runs as `NT SERVICE\<name>`; grant that account access to the folders it needs, then `Start-Service <name>`.

`service-wrapper.exe run -config <file>` in a terminal runs the same thing without a service; Ctrl+C stops it.
