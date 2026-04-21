FROM golang:1.24-alpine AS builder
RUN apk upgrade --no-cache
WORKDIR /app

ENV GOPROXY=https://go.iranserver.com/repository/go/
ENV GOSUMDB=off
ENV GO111MODULE=on

COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o ratelimiter ./cmd/server

FROM gcr.io/distroless/static:nonroot
WORKDIR /app
COPY --from=builder /app/ratelimiter .
ENTRYPOINT ["./ratelimiter"]
