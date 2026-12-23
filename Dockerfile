FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
WORKDIR /src
RUN apk add --no-cache make
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY Makefile ./
COPY cmd/ cmd/
COPY internal/ internal/
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG REVISION=unknown
RUN make build

FROM scratch
ARG VERSION=dev
ARG REVISION=unknown
LABEL org.opencontainers.image.title="Searcharr" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.source="https://github.com/cornfeedhobo/searcharr" \
      org.opencontainers.image.version="$VERSION" \
      org.opencontainers.image.revision="$REVISION"
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY LICENSE internal/web/static/NOTICE /usr/share/doc/searcharr/
COPY --from=build /src/bin/searcharr /searcharr
USER 65532:65532
EXPOSE 8000
STOPSIGNAL SIGTERM
ENTRYPOINT ["/searcharr"]
