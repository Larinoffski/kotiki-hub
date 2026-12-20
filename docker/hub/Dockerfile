FROM golang:1.26.12-bookworm AS dev

ENV GOCACHE=/tmp/kotiki-hub-go-cache
WORKDIR /src

FROM dev AS build

COPY go.mod ./
COPY cmd/ ./cmd/
RUN CGO_ENABLED=0 go build -trimpath -o /kotiki-hub ./cmd/hub

FROM scratch AS runtime

LABEL org.opencontainers.image.source="https://github.com/Larinoffski/kotiki-hub"
COPY --from=build /kotiki-hub /kotiki-hub
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/kotiki-hub"]
