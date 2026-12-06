FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 go build -o /server ./cmd/server
FROM alpine:3.22
RUN adduser -D app && mkdir /data && chown app /data
WORKDIR /app
COPY --from=build /server /app/server
COPY web /app/web
USER app
ENV DATA_DIR=/data
EXPOSE 8080
CMD ["/app/server"]
