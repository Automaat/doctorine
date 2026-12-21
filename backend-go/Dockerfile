FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/api ./cmd/api
RUN mkdir -p /out/uploads

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates fonts-liberation poppler-utils util-linux tesseract-ocr tesseract-ocr-pol \
    && rm -rf /var/lib/apt/lists/*
COPY --from=build /out/api /usr/local/bin/api
COPY --from=build --chown=65532:65532 /out/uploads /data/uploads
EXPOSE 8000
USER 65532:65532
HEALTHCHECK --interval=5s --timeout=3s --start-period=10s --retries=5 \
	CMD ["/usr/local/bin/api", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/api"]
