# ADR 0007: Thumbnail OCR in CGO builds

- Status: accepted
- Scope: server build, Docker image, CI

## Context

Series inference prefers episode numbers found in titles. For videos whose title carries none, an optional pass reads the
number from thumbnails with Tesseract through gosseract. That binding needs CGO, the Tesseract and Leptonica development
libraries at build time and their shared libraries plus trained data at runtime. Standalone release binaries must
cross-compile without these dependencies.

## Decision

Use Go's built-in `cgo` constraint for the native engine. The Nix devshell and Docker enable CGO and provide the
libraries and English model. The administrator setting controls whether the server runs recognition.

## Consequences

`task dev` and Docker use the same recognition engine. Standalone binaries built with `CGO_ENABLED=0` still infer
episodes from titles and report thumbnail recognition as unavailable.
