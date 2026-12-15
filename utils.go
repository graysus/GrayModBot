package main

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

func MatchesList(items []string, commaSeparatedList string) bool {
	for item := range strings.SplitSeq(commaSeparatedList, ",") {
		if slices.Contains(items, strings.TrimSpace(item)) {
			return true
		}
	}
	return false
}

func IsSnowflake(snowflake string) bool {
	_, err := strconv.ParseInt(snowflake, 10, 64)
	return err == nil
}

func TrimSpaceAll(slc []string) []string {
	for n, i := range slc {
		slc[n] = strings.TrimSpace(i)
	}
	return slc
}

func CommaSnowflakeList(item string) []string {
	items := []string{}
	for _, i := range TrimSpaceAll(strings.Split(item, ",")) {
		if IsSnowflake(i) {
			items = append(items, i)
		}
	}
	return items
}

func FmtDuration(duration time.Duration) string {
	return duration.String()
}
