# syntax=docker/dockerfile:1
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
ARG VERSION=docker
ARG TARGETOS=linux
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /out/swell-view-web ./cmd/swell-view-web \
 && mkdir /empty

# distroless/static ships CA certificates and runs as a non-root user.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/swell-view-web /usr/local/bin/swell-view-web
COPY --from=build --chown=nonroot:nonroot /empty /data
ENV SWELL_ADDR=:8080 \
    SWELL_DATA=/data/spots.json
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/swell-view-web"]
