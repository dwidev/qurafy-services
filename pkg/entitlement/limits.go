// Package entitlement holds the capability limits that differ between the free
// package and Qurafy Pro. limits.go stays free of storage — the numbers are
// pure data; provider.go adds the resolution contract (Provider, Free,
// Resolver) that the domains share, but no storage of its own. The
// authoritative tier still comes from the subscription domain, wired in
// cmd/api.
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
	// GroupHostMaxGroups is how many groups one reader may host at once
	// (BR-GROUP-7). Join as a member is always free and unlimited (BR-GROUP-6),
	// so this gates hosting only.
	GroupHostMaxGroups int
	// GroupMaxMembers is the member capacity of one group, decided by the
	// host's package (BR-GROUP-7). Bounds only new members; a group that is
	// already larger after a downgrade keeps its people (BR-GROUP-14).
	GroupMaxMembers int
}

// LimitsFor returns the limits of a tier. An unknown tier falls back to free,
// so an unrecognised value can never unlock paid capacity by accident.
func LimitsFor(tier Tier) Limits {
	if tier == TierPro {
		return Limits{
			PauseMaxDays:           0,
			PauseMaxCount:          0,
			PauseMaxTotalShiftDays: 0,
			ReminderMaxPerDay:      3,
			GroupHostMaxGroups:     0, // 0 = unmetered: Pro hosts several groups
			GroupMaxMembers:        50,
		}
	}

	// Free has no explicit total-shift cap in the product document; it is
	// bounded by 2 pauses of 5 days, so 10 days is the derived ceiling.
	return Limits{
		PauseMaxDays:           5,
		PauseMaxCount:          2,
		PauseMaxTotalShiftDays: 10,
		ReminderMaxPerDay:      1,
		GroupHostMaxGroups:     1,
		GroupMaxMembers:        5,
	}
}
