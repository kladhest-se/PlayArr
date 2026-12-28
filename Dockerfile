FROM golang:1.27.5-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS build
WORKDIR /app
COPY go.* ./
RUN go mod download
COPY internal/ ./internal/
COPY *.go index.html app.css arr-ui.css arr-ui.js app.js presentation.js ./
COPY synology/app/config synology/app/config
RUN CGO_ENABLED=0 go test ./... && CGO_ENABLED=0 go build -trimpath -o /playarr .
FROM denoland/deno:bin@sha256:dcadea25f8b10026c9242f00d966e51563ef3adaee5d25cc9d2ae416835980c6 AS deno
FROM python:3.13-slim@sha256:8ecf205d1da0963036b80808e1d91b2a92c6eb305ecf9e663b5b4934e33d0f1f
RUN apt-get update && apt-get install -y --no-install-recommends ffmpeg ca-certificates && rm -rf /var/lib/apt/lists/* && pip install --no-cache-dir 'yt-dlp[default]==2026.12.12' 'svtplay-dl==4.223' && mkdir /config /media/playarr && chown 10001:10001 /config /media/playarr
COPY --from=deno /deno /usr/local/bin/deno
COPY --from=build /playarr /usr/local/bin/playarr
ENV PLAYARR_CONFIG=/config PLAYARR_MEDIA=/media/playarr PLAYARR_ADDR=:8786 HOME=/config
USER 10001:10001
EXPOSE 8786
ENV ARR_DOCKER=1
ENTRYPOINT ["/usr/local/bin/playarr"]
