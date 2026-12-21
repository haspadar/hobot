## Why
A single browser stage hides differences between headless and headed Chromium. A solver row also fails to identify the underlying HTTP transport. Operators need distinct results that can be replayed by the same API

## What Changes
- Try headless and headed Chromium separately in Docker, using private Xvfb for headed runs
- Select browser_mode per browser operation and preserve the service default when omitted
- Try each named solver over HTTP and TLS fingerprint on eligible direct routes
- Preserve the budget, unsafe-method stop, cancellation, route restrictions and one preferred operation

## Impact
Interactive and structured discovery gain separate attempts. Existing browser operations without browser_mode retain their behavior
