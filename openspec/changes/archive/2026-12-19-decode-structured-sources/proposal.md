# Decode structured response sources

## Why
HTML extraction currently interprets legacy encoded response bytes as UTF-8. XML documents need namespace-aware ordered text selection and bounded gzip-file decoding independently of HTML recovery.

## What Changes
- Decode plain HTML using standard HTTP/BOM/meta charset precedence before parsing, preserving ordinary body/base64 bytes
- Add plain named xml_value with an explicit XML element path, namespace URI and ordered text array; use the existing 16 MiB structured source policy and 4 MiB result policy
- Recognize gzip files by magic bytes after HTTP decoding; reject DTD, malformed XML and excessive depth/tokens
- Add confirmed opt-in bounded RE2 source matching and increase XPath expression length to 1024 bytes

## Impact
Only opt-in structured extraction changes. No URL discovery, resource loading, browser behavior or external fixtures.

## Confirmed extension
A confirmed caller requirement adds opt-in bounded RE2 matching over decoded plain source text, including scripts/comments, without URL loading. Patterns are limited to 1024 bytes, source to 16 MiB, matches to 10000 and aggregate encoded output to 4 MiB; excess fails atomically. XPath expression length increases to 1024 bytes while syntax and work bounds remain unchanged.

## Confirmed review correction
Use a cumulative rune-read × instruction budget across all suffix searches with per-read cancellation. Reject boundary assertions and nullable patterns. Allow optional CSS exclude on text while preserving concatenation.
