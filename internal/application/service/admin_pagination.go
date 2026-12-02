package service

import (
	"regexp"
	"strings"

	"github.com/tahedig/too-good-to-go/backend/internal/domain/exception"
)

const (
	AdminDefaultPage  = 1
	AdminDefaultLimit = 20
	AdminMaxLimit     = 100
	AdminMaxSearchLen = 100
)

var whitespacePattern = regexp.MustCompile(`\s+`)

func ParseAdminPagination(page, limit int) (int, int, []exception.FieldError) {
	var fields []exception.FieldError
	if page < 1 {
		page = AdminDefaultPage
		fields = append(fields, exception.FieldError{Field: "page", Message: "must be at least 1"})
	}
	if limit == 0 {
		limit = AdminDefaultLimit
	}
	if limit < 1 || limit > AdminMaxLimit {
		fields = append(fields, exception.FieldError{Field: "limit", Message: "must be between 1 and 100"})
	}
	return page, limit, fields
}

func NormalizeAdminSearch(search string) (string, []exception.FieldError) {
	search = strings.TrimSpace(search)
	search = whitespacePattern.ReplaceAllString(search, " ")
	if len([]rune(search)) > AdminMaxSearchLen {
		return "", []exception.FieldError{{Field: "search", Message: "must be 100 characters or fewer"}}
	}
	return search, nil
}

func EscapeAdminSearch(search string) string {
	search = strings.ReplaceAll(search, `\`, `\\`)
	search = strings.ReplaceAll(search, `%`, `\%`)
	search = strings.ReplaceAll(search, `_`, `\_`)
	return search
}
