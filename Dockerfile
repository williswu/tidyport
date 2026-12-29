FROM golang:1.23-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/tidyport ./cmd/tidyport

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /out/tidyport /usr/local/bin/tidyport
EXPOSE 8080
VOLUME ["/data", "/media"]
ENTRYPOINT ["/usr/local/bin/tidyport"]
