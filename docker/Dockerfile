# syntax=docker/dockerfile:1
# UI_BUILD selects the UI source: `frontend` builds it here, `frontend-prebuilt` reuses a CI artifact in .ci/ui.
ARG UI_BUILD=frontend
# Release version recorded in the image labels.
ARG VERSION=dev
# Explicit yt-dlp release. The weekly refresh in release.yml overrides it with the latest PyPI release
# so a rebuilt image picks up YouTube extractor fixes; local builds stay reproducible.
ARG YT_DLP_VERSION=2026.10.26

# Base images are pinned by tag AND digest (dependabot's docker ecosystem bumps both).
FROM oven/bun:1.5.0@sha256:01967713f1169462f5d7a800801b3371a1061262bb44b9425a9049cee5d8eed8 AS frontend
WORKDIR /src
COPY tsconfig.json LICENSE ./
COPY apps/client/package.json apps/client/bun.lock ./apps/client/
RUN cd apps/client && bun install --frozen-lockfile
COPY apps/client ./apps/client
RUN bun run --cwd apps/client build && mkdir -p /src/client && cp -R apps/client/dist /src/client/dist

FROM scratch AS frontend-prebuilt
COPY .ci/ui/ /src/client/dist/

FROM ${UI_BUILD} AS ui

FROM golang:1.27-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS ocr
WORKDIR /src
RUN apt-get update && apt-get install -y --no-install-recommends cmake ninja-build pkg-config libpng-dev libtiff-dev libjpeg-dev \
    && rm -rf /var/lib/apt/lists/*
ADD --checksum=sha256:fa2b40c5caea96d1bb93a97486262aed8731b69ce25a84a6bf5d25323e33f631 https://codeload.github.com/DanBloomBerg/leptonica/tar.gz/refs/tags/1.87.0 leptonica.tar.gz
RUN mkdir leptonica && tar -xzf leptonica.tar.gz -C leptonica --strip-components=1 \
    && cmake -G Ninja -S leptonica -B build-lept -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=ON \
        -DSTRICT_CONF=ON -DENABLE_GIF=OFF -DENABLE_WEBP=OFF -DENABLE_OPENJPEG=OFF \
    && cmake --build build-lept --parallel 8 && cmake --install build-lept --strip
ADD --checksum=sha256:a8dbf8b8c8ee427ff6ad1d99116502feaf59440af1adb893caf60a6576826cf4 https://codeload.github.com/tesseract-ocr/tesseract/tar.gz/refs/tags/5.5.4 tesseract.tar.gz
RUN mkdir tesseract && tar -xzf tesseract.tar.gz -C tesseract --strip-components=1 \
    && cmake -G Ninja -S tesseract -B build-tess -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=ON \
        -DBUILD_TRAINING_TOOLS=OFF -DDISABLE_CURL=ON -DDISABLE_ARCHIVE=ON -DOPENMP_BUILD=ON \
    && cmake --build build-tess --parallel 8 && cmake --install build-tess --strip && ldconfig

FROM ocr AS backend
ENV CGO_ENABLED=1
WORKDIR /src/apps/server
COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download
COPY apps/server ./
COPY --from=ui /src/client/dist ./internal/ui/dist
RUN go build -trimpath -ldflags='-s -w' -o /viyu . \
    && go test -c -trimpath -o /ocr.test ./internal/series/ocr

FROM denoland/deno:bin-2.9.10@sha256:dcadea25f8b10026c9242f00d966e51563ef3adaee5d25cc9d2ae416835980c6 AS deno

FROM python:3.15-slim-bookworm@sha256:d774b04182cb28e408cc2857045ca7de23fcd4e813e901ea7c7038c0f43c8017
ARG VERSION
ARG YT_DLP_VERSION
LABEL org.opencontainers.image.title="Viyu" \
      org.opencontainers.image.source="https://github.com/KevinBonnoron/viyu" \
      org.opencontainers.image.version="${VERSION}" \
      org.viyu.yt-dlp.version="${YT_DLP_VERSION}"
# tini runs as PID 1 so the yt-dlp/ffmpeg child processes spawned by the server are reaped.
RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates ffmpeg tini libpng16-16 libtiff6 libjpeg62-turbo libgomp1 libstdc++6 \
    && rm -rf /var/lib/apt/lists/* \
    && pip install --no-cache-dir "yt-dlp[default]==${YT_DLP_VERSION}" \
    && groupadd --gid 1000 viyu \
    && useradd --create-home --uid 1000 --gid viyu viyu \
    && mkdir -p /app/pb_data /usr/share/tesseract-ocr/5/tessdata && chown viyu:viyu /app/pb_data
RUN --mount=type=bind,from=ocr,source=/usr/local/lib,target=/ocr-libs \
    cp -P /ocr-libs/lib*.so.* /usr/local/lib/ && ldconfig
ENV TESSDATA_PREFIX=/usr/share/tesseract-ocr/5/tessdata
ADD --chmod=0644 --checksum=sha256:daa0c97d651c19fba3b25e81317cd697e9908c8208090c94c3905381c23fc047 https://raw.githubusercontent.com/tesseract-ocr/tessdata/ced78752cc61322fb554c280d13360b35b8684e4/eng.traineddata /usr/share/tesseract-ocr/5/tessdata/eng.traineddata
COPY --from=backend /viyu /usr/local/bin/viyu
COPY --from=deno /deno /usr/local/bin/deno
USER 1000:1000
RUN --mount=type=bind,from=backend,source=/ocr.test,target=/ocr.test /ocr.test -test.run '^TestTesseract'
VOLUME /app/pb_data
EXPOSE 8090
# The probe is the server binary itself: no interpreter dependency, loopback never goes through
# HTTP(S)_PROXY. Set VIYU_HEALTHCHECK_URL when overriding --http.
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
    CMD ["/usr/local/bin/viyu", "healthcheck"]
ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/viyu"]
CMD ["serve", "--http=0.0.0.0:8090", "--dir=/app/pb_data"]
