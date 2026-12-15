## Why
Transport capability checks, response facts and resource bounds must be consistent while preserving the distinct legacy, explicit-policy and diagnostic replay rules.

## What Changes
- Reject unavailable transport capabilities before any upstream I/O
- Share response facts and honor terminal header presence with documented rate-limit exceptions
- Observe compressed progress before automatic gzip decoding on both plain transports
- Return safe stable failures and require one bounded solver JSON response
- Bound clearance retention and independent cold solves without breaking coalescing or caller cancellation

## Impact
Plain transport assembly, retry decisions, public error text, solver replies and clearance cache lifecycle
