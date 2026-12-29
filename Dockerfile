# 1. build the React admin  2. test and build the Go server with everything inside  3. a tiny final image
FROM node:22-alpine AS admin
WORKDIR /src
COPY admin/package*.json ./
RUN npm ci
COPY admin/ .
RUN npm run build

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY app/go.mod app/go.sum ./
RUN go mod download
COPY app/ .
COPY --from=admin /src/dist/ ./admin-dist/
RUN go test ./... && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /shajmaya .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates && adduser -D -u 10001 app && mkdir /data && chown app /data
USER app
COPY --from=build /shajmaya /shajmaya
ENTRYPOINT ["/shajmaya"]
