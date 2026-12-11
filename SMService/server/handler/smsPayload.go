package handler

import "strings"

func normalizeContentID(value string) string {
	return strings.Trim(strings.TrimSpace(value), "<>")
}
