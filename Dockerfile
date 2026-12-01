# Build stage
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 \
	GOOS=$TARGETOS \
	GOARCH=$TARGETARCH \
	go build -trimpath -ldflags="-s -w" -o /gonos .

# Runtime stage
FROM scratch
# Root certificates for HTTPS
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /gonos /gonos
USER 65532:65532
EXPOSE 4554
ENTRYPOINT ["/gonos"]
