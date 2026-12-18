FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./

ARG TARGETOS
ARG TARGETARCH
ARG VERSION=0.1.0
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
    -ldflags="-s -w -X main.version=$VERSION" -o /midea-dehumidifier .

FROM scratch

LABEL org.opencontainers.image.source="https://github.com/jpillora/midea-dehumidifier-homeassistant-addon" \
      org.opencontainers.image.title="Midea Dehumidifier" \
      org.opencontainers.image.licenses="MIT" \
      io.hass.type="addon"

COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /midea-dehumidifier /midea-dehumidifier
ENTRYPOINT ["/midea-dehumidifier"]
