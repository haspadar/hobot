## Why
A fixed bottom-right control is hard to discover when only a few rows fill a large terminal. Restoring the terminal on exit loses the evidence behind the summary

## What Changes
- Place Skip on the left immediately below the visible tree, keeping the control accessible when rows overflow
- Restore the safe attempt table to scrollback on completion and cancellation, retaining the existing summary, preferred operation and report label
- Replace one private per-user report in temporary storage so the printed path stays short

## Impact
Only the foreground interactive terminal changes. Transport selection, structured reports and non-interactive output remain unchanged
