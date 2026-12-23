package telemetry

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

var ErrNoValues = errors.New("an enum gauge needs at least one value")

func Enum(meter metric.Meter, name, label string, values []string, current func() string, options ...metric.Int64ObservableGaugeOption) error {
	if len(values) == 0 {
		return ErrNoValues
	}
	known := append([]string(nil), values...)
	_, err := meter.Int64ObservableGauge(name, append(append([]metric.Int64ObservableGaugeOption(nil), options...), metric.WithInt64Callback(
		func(_ context.Context, observer metric.Int64Observer) error {
			now := current()
			for _, value := range known {
				observed := int64(0)
				if value == now {
					observed = 1
				}
				observer.Observe(observed, metric.WithAttributes(attribute.String(label, value)))
			}
			return nil
		},
	))...)
	return err
}
