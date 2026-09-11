FROM golang:1.27.1-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /offer ./cmd/server
FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates poppler-utils libreoffice-writer fonts-dejavu-core && rm -rf /var/lib/apt/lists/* && useradd -u 10001 -m offer
COPY --from=build /offer /usr/local/bin/offer
USER offer
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --retries=3 CMD ["offer", "healthcheck"]
CMD ["offer"]
