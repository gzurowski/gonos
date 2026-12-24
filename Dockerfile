# Build stage
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 \
	GOOS=$TARGETOS \
	GOARCH=$TARGETARCH \
	go build -trimpath -tags timetzdata -ldflags="-s -w" -o /gonos ./cmd/gonos

# Runtime stage
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /gonos /gonos
USER 65532:65532
EXPOSE 4554
ENTRYPOINT ["/gonos"]
