# Builds the API into a small image. The migrations and sheets are not in it:
# the "Deploy data" workflow applies them from the repository.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/api /api
# The host sets PORT (Render does); 8080 is the local default.
ENV PORT=8080
EXPOSE 8080
ENTRYPOINT ["/api"]
