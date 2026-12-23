package keepalive

import "time"

const (
	maxBackoff       = 2 * time.Minute
	backoffThreshold = 3
	jitterSpread     = 0.2
)

func backoffDelay(interval time.Duration, result string, streak int, jitter float64) time.Duration {
	threshold := backoffThreshold
	if result == ResultAuthError {
		threshold = 1
	}
	if result == ResultOK || streak < threshold {
		return interval
	}
	limit := max(maxBackoff, interval)
	delay := interval
	for range streak - threshold + 1 {
		delay *= 2
		if delay >= limit {
			delay = limit
			break
		}
	}
	return time.Duration(float64(delay) * (1 - jitterSpread + 2*jitterSpread*jitter))
}
