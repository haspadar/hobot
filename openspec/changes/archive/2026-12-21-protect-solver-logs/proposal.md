# Protect request data in FlareSolverr logs

## Why
The pinned FlareSolverr logs incoming request bodies at INFO, exposing proxy credentials and URLs in Docker logs.

## What Changes
- Set the minimum log level to WARNING in Compose and native managed containers
- Refuse unsafe reuse without stopping an existing container
- Cover request logging with a local synthetic credential
