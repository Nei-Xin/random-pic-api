FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod main.go ./
COPY internal/ ./internal/
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build \
    -trimpath -ldflags="-s -w" -o /out/random-pic-api .

FROM scratch
COPY --from=build /out/random-pic-api /random-pic-api
WORKDIR /var/www/html
USER 65532:65532
ENV RANDOM_PIC_LISTEN=:80 RANDOM_PIC_ROOT=/var/www/html
EXPOSE 80
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD ["/random-pic-api", "-healthcheck"]
ENTRYPOINT ["/random-pic-api"]
