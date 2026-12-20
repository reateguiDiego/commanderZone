FROM golang:1.22.12-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /web-api .
FROM scratch
COPY --from=build /web-api /web-api
ENTRYPOINT ["/web-api"]
