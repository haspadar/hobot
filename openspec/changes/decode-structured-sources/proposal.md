# Decode structured response sources

## Why
HTML extraction currently interprets legacy encoded response bytes as UTF-8. XML documents need namespace-aware ordered text selection and bounded gzip-file decoding independently of HTML recovery.

## What Changes
- Decode plain HTML using standard HTTP/BOM/meta charset precedence before parsing, preserving ordinary body/base64 bytes
- Add plain named xml_value with an explicit XML element path, namespace URI and ordered text array; use the existing 16 MiB structured source policy and 4 MiB result policy
- Recognize gzip files by magic bytes after HTTP decoding; reject DTD, malformed XML and excessive depth/tokens
- Describe a future bounded source-pattern option without implementing it

## Impact
Only opt-in structured extraction changes. No URL discovery, resource loading, browser behavior or external fixtures.
