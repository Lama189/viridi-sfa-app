package domain

import "time"

var BusinessLocation = time.FixedZone("Asia/Tashkent", 5*60*60)

func BusinessDay(now time.Time) time.Time {
	local := now.In(BusinessLocation)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, BusinessLocation)
}
