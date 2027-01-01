FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/housereviwer .

FROM alpine:3.21
WORKDIR /app
RUN apk add --no-cache ca-certificates wget
COPY --from=build /out/housereviwer /app/housereviwer
COPY migrations /app/migrations
ENV PORT=8080
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=5s --start-period=90s --retries=5 CMD wget -qO- http://127.0.0.1:8080/api/health || exit 1
CMD ["/app/housereviwer"]
