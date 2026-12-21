FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm AS dev

ENV GOCACHE=/tmp/kotiki-hub-go-cache
WORKDIR /src

FROM dev AS build

ARG TARGETOS
ARG TARGETARCH
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -o /kotiki-hub ./cmd/hub

FROM scratch AS runtime

LABEL org.opencontainers.image.source="https://github.com/Larinoffski/kotiki-hub"
COPY --from=build /kotiki-hub /kotiki-hub
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/kotiki-hub"]
