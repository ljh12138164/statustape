FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/statustape ./cmd/statustape

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata wget
WORKDIR /app
COPY --from=builder /out/statustape /app/statustape
COPY config/services.yaml /app/config/services.yaml
COPY migrations /app/migrations
EXPOSE 8092
ENTRYPOINT ["/app/statustape"]
CMD ["serve"]
