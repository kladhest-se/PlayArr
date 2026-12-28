FROM debian:bookworm-slim@sha256:89752e4ca018819124905ecbc6990f385c0e2aab3b7cf7ccb104d7ad3fc5ab5b
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/* && mkdir /config /media/playarr && chown 10001:10001 /config /media/playarr
COPY bin/ /usr/local/bin/
ENV PLAYARR_CONFIG=/config PLAYARR_MEDIA=/media/playarr PLAYARR_ADDR=:8786 HOME=/config
USER 10001:10001
EXPOSE 8786
ENTRYPOINT ["/usr/local/bin/playarr"]
