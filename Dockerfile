FROM node:24-slim AS frontend-build
ARG VITE_TURNSTILE_SITE_KEY
ENV VITE_TURNSTILE_SITE_KEY=$VITE_TURNSTILE_SITE_KEY
WORKDIR /app/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend ./
# Validate public-page asset references against the files bundled below.
COPY backend/cmd/server/main.go backend/cmd/server/ortu_portal_page.go backend/cmd/server/ujian_online_page.go /app/backend/cmd/server/
RUN npm run build

FROM golang:1.25-alpine AS backend-build
WORKDIR /app/backend
COPY backend/go.mod backend/go.sum ./
RUN --mount=type=cache,id=pkbm-go-mod,target=/go/pkg/mod \
    go mod download -x
COPY backend ./
RUN --mount=type=cache,id=pkbm-go-mod,target=/go/pkg/mod \
    --mount=type=cache,id=pkbm-go-build,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /pkbm-server ./cmd/server

# Extract only client tools and their shared libraries from the official image.
# Keep both Alpine versions aligned. No APK mirror or database server is needed.
FROM postgres:17-alpine3.24 AS pg-tools
RUN set -eu; \
    mkdir -p /tools/usr/local/bin; \
    cp /usr/local/bin/pg_dump /usr/local/bin/psql /usr/local/bin/gosu /tools/usr/local/bin/; \
    for tool in pg_dump psql; do \
        ldd "/usr/local/bin/$tool" > "/tmp/$tool.libs"; \
    done; \
    awk '$2 == "=>" && $3 ~ /^\// {print $3}' /tmp/*.libs | sort -u > /tmp/libraries; \
    while read -r lib; do \
        case "$lib" in */ld-musl-*|*/libc.musl-*) continue ;; esac; \
        mkdir -p "/tools$(dirname "$lib")"; \
        cp -L "$lib" "/tools$lib"; \
    done < /tmp/libraries

FROM alpine:3.24
WORKDIR /app
COPY --from=pg-tools /tools/ /
RUN test -s /etc/ssl/certs/ca-certificates.crt \
    && addgroup -S -g 10001 lms \
    && adduser -S -D -H -u 10001 -G lms lms \
    && gosu lms pg_dump --version \
    && gosu lms psql --version \
    && mkdir -p /app/backups /app/uploads \
    && chown -R lms:lms /app
COPY --from=backend-build /pkbm-server ./pkbm-server
COPY --from=frontend-build /app/frontend/dist ./public
COPY deploy/entrypoint.sh /usr/local/bin/pkbm-entrypoint
RUN chmod 0755 /usr/local/bin/pkbm-entrypoint
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=10s --start-period=15s --retries=3 CMD wget --spider -q http://127.0.0.1:8080/health || exit 1
ENTRYPOINT ["/usr/local/bin/pkbm-entrypoint"]
CMD ["./pkbm-server"]
