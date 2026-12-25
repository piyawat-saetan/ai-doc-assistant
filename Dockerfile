# One image that serves the web app and the API. Built for the public demo (see render.yaml):
# DEMO=true means answers quote the manual and search is by keyword, so no paid API is ever called.

FROM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY server/go.mod server/go.sum ./
RUN go mod download
COPY server/ ./
RUN CGO_ENABLED=0 go build -o /out/ai-doc-assistant .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
WORKDIR /app/server
COPY --from=server /out/ai-doc-assistant ./
COPY docs /app/docs
COPY --from=web /web/dist /app/web
ENV DEMO=true WEB_DIR=/app/web DOCS_DIR=/app/docs GIN_MODE=release PORT=8080
EXPOSE 8080
USER nobody
CMD ["./ai-doc-assistant"]
