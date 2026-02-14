# az-auth-proxy

A local development proxy that emulates the Azure App Service Managed Identity token endpoint. Containers running in Docker Compose or Kubernetes (k3d, minikube) can use `ManagedIdentityCredential` / `DefaultAzureCredential` without any code changes — the proxy acquires real tokens using your local Azure CLI or azd credentials.

## How it works

Azure SDKs detect App Service managed identity when `IDENTITY_ENDPOINT` and `IDENTITY_HEADER` environment variables are set. The SDK sends a GET request to the identity endpoint, and this proxy responds with a real token obtained from your local `az` or `azd` login session.

## Quick start

### Docker Compose

```bash
# Make sure you're logged in
az login

# Start the proxy
docker compose up --build
```

Then configure your application container:

```yaml
services:
  your-app:
    environment:
      - IDENTITY_ENDPOINT=http://az-auth-proxy:8080
      - IDENTITY_HEADER=my-secret
    depends_on:
      az-auth-proxy:
        condition: service_healthy
```

### Host binary

For Windows (where `~/.azure` tokens are DPAPI-encrypted and unreadable from Linux containers), or if you prefer a lighter setup:

```bash
go build -o az-auth-proxy .
./az-auth-proxy
```

Then point containers at the host:

```yaml
environment:
  - IDENTITY_ENDPOINT=http://host.docker.internal:8080
  - IDENTITY_HEADER=my-secret
```

For Kubernetes, use `host.k3d.internal` or `host.minikube.internal` instead.

### Kubernetes

```bash
# Edit k8s/secret.yaml with your chosen secret, then:
kubectl apply -f k8s/
```

Set `IDENTITY_ENDPOINT=http://az-auth-proxy:8080` and `IDENTITY_HEADER` on your application pods.

## Configuration

| Environment Variable | Default | Description |
|---|---|---|
| `AZ_AUTH_PROXY_PORT` | `8080` | Listen port |
| `AZ_AUTH_PROXY_HEADER` | (auto-generated) | Shared secret for `IDENTITY_HEADER` validation |
| `AZ_AUTH_PROXY_LOG_LEVEL` | `info` | Log level: `debug`, `info`, `warn`, `error` |

## Endpoints

| Path | Description |
|---|---|
| `/`, `/token`, `/metadata/identity/oauth2/token` | Token endpoint (mirrors App Service managed identity) |
| `/healthz` | Health check |

The token endpoint accepts both `X-IDENTITY-HEADER` (api-version 2019-08-01) and `Secret` (api-version 2017-09-01) headers.

## Deployment modes

| Platform | Mode | Container reaches proxy via |
|---|---|---|
| Linux/macOS | Container (mounts `~/.azure`) | `http://az-auth-proxy:8080` |
| Windows | Host binary | `http://host.docker.internal:8080` |
| k3d | Host binary | `http://host.k3d.internal:8080` |
| minikube | Host binary | `http://host.minikube.internal:8080` |

Windows cannot use container mode because `~/.azure/msal_token_cache.bin` is DPAPI-encrypted and unreadable from Linux containers.

## Development

```bash
# Run tests
go test ./...

# Run integration tests (requires az login)
AZ_AUTH_PROXY_INTEGRATION=1 go test ./...

# Build
go build -o az-auth-proxy .
```
