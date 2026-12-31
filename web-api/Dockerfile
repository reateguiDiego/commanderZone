FROM golang:1.22.12-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY *.go ./
COPY card_rules_keywords.tsv ./
COPY migrations ./migrations
RUN CGO_ENABLED=0 go build -trimpath -o /web-api .
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /web-api /web-api
EXPOSE 8092
HEALTHCHECK --interval=10s --timeout=4s --retries=5 CMD ["/web-api", "healthcheck"]
ENTRYPOINT ["/web-api"]


