FROM golang:1.27.1-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -o /neurobox .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /neurobox /neurobox
ENV NEUROBOX_ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/neurobox"]
