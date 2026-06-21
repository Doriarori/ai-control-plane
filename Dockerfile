FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /acp ./cmd/acp

FROM alpine:3.19
RUN apk add --no-cache ca-certificates
COPY --from=builder /acp /usr/local/bin/acp
EXPOSE 8080
ENTRYPOINT ["acp"]
