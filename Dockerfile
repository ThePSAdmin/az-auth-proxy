FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /az-auth-proxy .

FROM mcr.microsoft.com/azure-cli:latest

COPY --from=builder /az-auth-proxy /usr/local/bin/az-auth-proxy

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --retries=3 \
  CMD ["az-auth-proxy", "healthcheck"]

ENTRYPOINT ["az-auth-proxy"]
