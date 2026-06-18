# ---- build stage ----
FROM golang:1.25 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/app ./cmd/app

# ---- runtime stage ----
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata && adduser -D -u 10001 appuser

WORKDIR /app
COPY --from=build /out/app ./app
COPY configs ./configs
COPY swagger.yaml ./swagger.yaml

USER appuser
EXPOSE 8080
ENV CONFIG_PATH=configs/local.yaml
ENTRYPOINT ["/app/app"]
