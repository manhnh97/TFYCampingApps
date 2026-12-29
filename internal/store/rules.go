package store

import "time"

func effectiveLimit(tier string, maxApps int) int {
	if tier == "free" || tier == "" {
		if maxApps < 1 {
			return 1
		}
		if maxApps > 1 {
			return 1
		}
		return maxApps
	}
	if maxApps < 1 {
		return 1
	}
	return maxApps
}

func expired(expire *time.Time, today time.Time) bool {
	if expire == nil {
		return false
	}
	y, m, d := today.UTC().Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	ey, em, ed := expire.UTC().Date()
	exp := time.Date(ey, em, ed, 0, 0, 0, 0, time.UTC)
	return exp.Before(day)
}
