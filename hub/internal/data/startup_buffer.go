package data

import (
	"math"
	"strconv"
	"strings"
)

func ComputeStartupBuffer(strategyStartupCandles int, timeframes []string) int {
	if len(timeframes) <= 1 {
		return int(math.Ceil(float64(strategyStartupCandles) * 1.2))
	}
	minTF := 0
	maxTF := 0
	for _, timeframe := range timeframes {
		minutes := timeframeMinutes(timeframe)
		if minutes == 0 {
			continue
		}
		if minTF == 0 || minutes < minTF {
			minTF = minutes
		}
		if minutes > maxTF {
			maxTF = minutes
		}
	}
	if minTF == 0 || maxTF == 0 {
		return int(math.Ceil(float64(strategyStartupCandles) * 1.2))
	}
	buffer := float64(strategyStartupCandles) * (float64(maxTF) / float64(minTF)) * 1.2
	return int(math.Ceil(buffer))
}

func timeframeMinutes(timeframe string) int {
	if timeframe == "" {
		return 0
	}
	unit := timeframe[len(timeframe)-1:]
	value, err := strconv.Atoi(timeframe[:len(timeframe)-1])
	if err != nil {
		return 0
	}
	switch strings.ToLower(unit) {
	case "m":
		return value
	case "h":
		return value * 60
	case "d":
		return value * 1440
	default:
		return 0
	}
}
