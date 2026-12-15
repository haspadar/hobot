# Browser binary capacity measurement

Measured on 2026-12-13 locally on macOS with Chrome 158, one native Hobot service and one sequential loopback client. The configured browser binary limit was 104857600 bytes; the fixture used a 30000 ms operation timeout. This is a capacity observation on this environment, not an RSS ceiling or a production concurrency recommendation.

The executable fixture generated a small PNG padded to exactly 104857600 bytes and verified the decoded response against the original bytes. All seven success/refusal/error checks passed in 3.16 seconds. The sampled maximum summed RSS of the Go service and all its Chromium descendants was 2435728 KiB (about 2.32 GiB). Go alone peaked at 1283168 KiB, Chromium descendants at 1713152 KiB, and the separate fixture server/client at 535024 KiB. Component maxima occur at different times and must not be added as one simultaneous peak

A partial config set browser_base64_limit=8192, then the explicit CLI override selected 16384. With a 4096-byte successful PNG and a separate 6291456-byte chunked oversized response, all checks passed in 2.01 seconds. The source sent all 6291456 bytes before output rejection. Go/Chromium summed RSS peaked at 1217840 KiB. Thus Network maxResourceBufferSize=limit and maxTotalBufferSize=2*limit do not cap Fetch.getResponseBody buffering. The API limit is an output-size guarantee, with an early rejection for an uncompressed advertised Content-Length above it; it is not a network-read or memory guarantee

An earlier controlled fixture served 104857600 spaces as text/plain instead of PNG. It hit the 30000 ms deadline and returned service HTTP 504 without a body. The sampled summed RSS peaked at 6589072 KiB (about 6.28 GiB). The response must be released to Chromium and its successful Network.loadingFinished observed to reject truncated success; renderer/parser allocations therefore depend on content as well as size. No general promise that every 100 MiB content type completes within thirty seconds is made

Sampling used ps pid/ppid/rss every 100 ms and followed descendants of the dedicated service and fixture PIDs. RSS sums can count shared pages more than once, do not measure unique physical memory, and miss shorter transients. Only these private measurement processes were stopped afterward. Browser favicon traffic was excluded from fixture source-operation counts

Reproduce the successful PNG boundary with the [public loopback recipe](../examples/browser-bytes/), `--size 104857600`. Reproduce the small override by configuring `--browser-base64-limit 16384` and running `--size 4096 --limit 16384 --oversized-body 6291456`. Ordinary DOM results retain their independent 4 MiB limit

The final capture binds Request-stage interception to the first main frame and linked redirected-request IDs. Iframe, image and meta-refresh fixtures preserve original bytes without another target request, including a foreign frame. A 4000-image fixture completed without sending resource requests. A separate full-queue regression confirms immediate fail-closed cancellation instead of blocking the CDP event loop. Closing the owned target through the browser before session detach is required: detach alone can resume paused redirects or resource requests

## Navigation cleanup

A local HTML fixture with a zero-delay meta refresh occasionally opened another URL
when the target was closed directly after capture. A second fixture reproduced the same
failure with cross-origin subresources. Closing the target can release pending requests as
the debugger detaches. Stop loading and navigate the owned tab to about:blank while Fetch
interception is still active, after the original main request has finished. Wait for the main frame to commit about:blank before detaching. The returned
headers and bytes are those captured from the main request. Repeat
the `KeepsOnlyInitialMainChain` test with the race detector when changing teardown.
