---
title: "Contributing & Testing"
weight: 40
---

# Contributing & Testing

## Running the Test Suite

Run all Go unit, integration, and documentation smoke tests (and vet checks):

```bash
go test ./...
go vet ./...
```

## Regenerating Function Documentation

Never hand-edit `functions.md`; regenerate it from code annotations:

```bash
go run ./cmd/docs/genfunctionmd
```

## Building and Verifying the Docs Portal Locally

Requires Hugo Extended (`v0.131.0`+):

```bash
git submodule update --init --recursive
hugo --source docs --minify --gc
```

Generated build directories (`docs/public/` and `docs/resources/`) are gitignored and must not be committed.
