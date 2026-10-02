// Package entitlement holds the capability limits that differ between the free
// package and Qurafy Pro. It is intentionally free of storage: the subscription
// tables arrive with the Pro phase, and the checks that matter now are the
// capability numbers, which are pure data.
//
// Source of the numbers: docs/core/subscription-feature-spec.md §1.3 and §2.
package entitlement

// Tier identifies the package a user is entitled to.
type Tier string

const (
	TierFree Tier = "free"
	TierPro  Tier = "pro"
)

// Limits is the binding set of numbers for one tier. A zero value means the
// capability is not limited.
type Limits struct {
	// PauseMaxDays is the longest single pause, counted inclusively.
	PauseMaxDays int
	// PauseMaxCount is how many pauses one plan may contain.
	PauseMaxCount int
	// PauseMaxTotalShiftDays caps the sum of every pause in one plan.
	PauseMaxTotalShiftDays int
	// ReminderMaxPerDay is the ceiling on reminders sent in one local day. The
	// free package never exceeds one because only the daily reminder is
	// available to it, and that one is free for good (MR-7).
	ReminderMaxPerDay int
}

// LimitsFor returns the limits of a tier. An unknown tier falls back to free,
// so an unrecognised value can never unlock paid capacity by accident.
func LimitsFor(tier Tier) Limits {
	if tier == TierPro {
		return Limits{
			PauseMaxDays:           30,
			PauseMaxCount:          6,
			PauseMaxTotalShiftDays: 90,
			ReminderMaxPerDay:      3,
		}
	}

	// Free has no explicit total-shift cap in the product document; it is
	// bounded by 2 pauses of 3 days, so 6 days is the derived ceiling.
	return Limits{
		PauseMaxDays:           3,
		PauseMaxCount:          2,
		PauseMaxTotalShiftDays: 6,
		ReminderMaxPerDay:      1,
	}
}
