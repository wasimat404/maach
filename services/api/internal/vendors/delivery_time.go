package vendors

import "time"

// A store's usual delivery time is the middle of how long its recent
// deliveries took, from the order being placed to its arriving. It is
// measured, not promised: nobody types it in, so nobody can type in ten
// minutes.
const (
	// DeliveryTimeWindow is how far back deliveries count, and how long a
	// figure stays worth showing after it was last worked out.
	DeliveryTimeWindow = 30 * 24 * time.Hour
	// DeliveryTimeOrders is how many of the most recent deliveries are used.
	DeliveryTimeOrders = 20
	// DeliveryTimeEnough is the fewest deliveries a figure is worked out
	// from. With fewer, one slow evening would be the store's usual time.
	DeliveryTimeEnough = 5
)

// UsualDeliveryMinutes is how long a store usually takes to deliver, from the
// two columns that record it (the figure and when it was worked out), or nil
// if that cannot be said: the store has not delivered enough lately, or the
// figure was worked out more than DeliveryTimeWindow ago.
func UsualDeliveryMinutes(minutes *int16, asOf *time.Time, now time.Time) *int16 {
	if minutes == nil || asOf == nil || now.Sub(*asOf) > DeliveryTimeWindow {
		return nil
	}
	return minutes
}
