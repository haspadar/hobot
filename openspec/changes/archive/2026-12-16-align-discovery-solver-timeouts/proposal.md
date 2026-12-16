# Align discovery solver timeouts

## Why
The request timeout currently cuts off solver work before its own deadline.

## What Changes
Allow shipped solver attempts and backoff in addition to the source request timeout, bounded by the discovery budget and cancellation. Keep ordinary methods and report structure unchanged.

## Impact
Cloudflare discovery and exported replay operation timeout; local fixture coverage.
