package domain

import "time"

// Clock 时钟接口，便于注入测试时钟
type Clock interface {
	Now() time.Time
}

// RealClock 真实时钟
type RealClock struct{}

func (RealClock) Now() time.Time {
	return time.Now()
}
