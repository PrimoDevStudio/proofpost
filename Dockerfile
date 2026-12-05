FROM node:22-alpine AS web
WORKDIR /src/dashboard
COPY dashboard/package.json dashboard/package-lock.json ./
RUN npm ci
COPY dashboard/ ./
RUN mkdir -p ../web/dist && npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /proofpost ./cmd/proofpost

FROM alpine:3.21
RUN apk add --no-cache ffmpeg ca-certificates && adduser -D -H proofpost && mkdir /data && chown proofpost /data
COPY --from=build /proofpost /usr/local/bin/proofpost
USER proofpost
ENV PROOFPOST_DATA=/data PROOFPOST_ADDR=:8080
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["proofpost"]
CMD ["serve"]
