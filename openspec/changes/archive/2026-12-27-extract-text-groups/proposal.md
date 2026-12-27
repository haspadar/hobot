## Why

Callers holding saved strings need ordered capture groups without creating HTML or fetching a source again.

## What Changes

- Add an exclusive texts input mode to POST /extract with named regex_groups results
- Return captures from the first RE2 match per input, preserving input order and explicit missing values
- Apply shared admission, deadline and aggregate limits with bounded compilation and matching work
- Publish the contract, executable offline example and validation tests

## Impact

- Affects offline extraction only; fetched result types and HTML extraction retain their contracts
- Adds no network, browser, profile or deployment configuration
