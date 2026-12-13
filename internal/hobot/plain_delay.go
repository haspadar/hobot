package hobot

import (
	"context"
	"fmt"
	"time"
)

func validatePlainDelay(ms int, mode string) error {
	if ms < 0 || ms > 30000 {
		return fmt.Errorf("delay_before_ms must be 0..30000")
	}
	if ms > 0 && mode != "" && mode != "plain" {
		return fmt.Errorf("delay_before_ms requires plain mode")
	}
	return nil
}

// Consume on the operation copy before admission and retry attempt contexts.
// Direct PlainFetcher calls use the same contract without needing decorators.
func consumePlainDelay(ctx context.Context, o *Operation) error {
	if err := validatePlainDelay(o.DelayBeforeMS, o.Mode); err != nil {
		return err
	}
	if o.DelayBeforeMS == 0 {
		return nil
	}
	if err := waitUntil(ctx, time.Now().Add(time.Duration(o.DelayBeforeMS)*time.Millisecond)); err != nil {
		return err
	}
	o.DelayBeforeMS = 0
	return nil
}
