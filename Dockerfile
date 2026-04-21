FROM golang:1.26-alpine AS builder
WORKDIR /app

ENV GOPROXY=https://go.iranserver.com/repository/go/
ENV GOSUMDB=off
ENV GO111MODULE=on

COPY go.mod ./
RUN go mod download
COPY . .
RUN go build -o ratelimiter .

FROM alpine:3.21
WORKDIR /app
COPY --from=builder /app/ratelimiter .
ENTRYPOINT ["./ratelimiter"]
