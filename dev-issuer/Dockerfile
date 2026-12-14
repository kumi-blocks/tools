FROM golang:1.27.5-alpine AS build
WORKDIR /src
ENV GOTOOLCHAIN=local CGO_ENABLED=0 GOFLAGS=-trimpath GOWORK=off
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY *.go ./
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -ldflags "-s -w" -o /out/dev-issuer .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/dev-issuer /dev-issuer
EXPOSE 8085
ENTRYPOINT ["/dev-issuer"]
CMD ["serve"]
