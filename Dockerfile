FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod *.go personality.txt ./
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /guard .
FROM scratch
COPY --from=build /guard /guard
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
USER 65532:65532
ENV LISTEN=:8090
ENTRYPOINT ["/guard"]
