# Build on the runner's native platform and cross-compile, so multi-arch
# builds don't need emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS builder
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /ecowitt-receiver .

FROM gcr.io/distroless/static:nonroot
COPY --from=builder /ecowitt-receiver /ecowitt-receiver
EXPOSE 8080
ENTRYPOINT ["/ecowitt-receiver"]
