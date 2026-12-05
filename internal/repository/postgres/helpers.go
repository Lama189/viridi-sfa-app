package postgres

import "strings"

func toDBEnum[T ~string](v T) string {
	return strings.ToUpper(string(v))
}

func fromDBEnum[T ~string](s string) T {
	return T(strings.ToLower(s))
}
