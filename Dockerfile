FROM golang:1.27.4-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./

RUN go mod tidy

COPY . .

RUN go build -ldflags="-s -w" -o whrelay_server ./cmd/server

FROM alpine:latest

RUN apk --no-cache add ca-certificates

WORKDIR /root/

COPY --from=builder /app/whrelay_server .

EXPOSE 8080

CMD ["./whrelay_server"]
