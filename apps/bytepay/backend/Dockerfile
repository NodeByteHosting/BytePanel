FROM golang:1.26-alpine AS build
ARG VERSION=development
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/billing ./cmd/billing \
  && mkdir -p /out/storage/app/public

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/billing /billing
# A new volume mounted here takes this ownership, so the nonroot user can write to it.
COPY --from=build --chown=nonroot:nonroot /out/storage /storage
EXPOSE 8080
ENTRYPOINT ["/billing", "-env", ""]
