# Stage 1: Build
FROM --platform=linux/amd64 golang:1.21-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git

COPY go.mod ./
RUN go mod download || true

COPY . .
RUN go mod tidy

# Force build for linux/amd64
RUN GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -a -installsuffix cgo -o server .

# Stage 2: Runtime
FROM --platform=linux/amd64 alpine:3.19

WORKDIR /app
RUN apk --no-cache add ca-certificates

COPY --from=builder /app/server .

EXPOSE 8080
CMD ["./server"]
