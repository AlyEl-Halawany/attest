# syntax=docker/dockerfile:1

FROM golang:1.25-alpine AS build
WORKDIR /src

# Dependencies first: this layer only changes when go.mod or go.sum changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/attestd ./cmd/attestd \
 && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/attest-worker ./cmd/attest-worker

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/attestd /attestd
COPY --from=build /out/attest-worker /attest-worker
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/attestd"]
