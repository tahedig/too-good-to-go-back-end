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
	AdminMaxPage      = 1_000_000
	AdminMaxSearchLen = 100
)

var whitespacePattern = regexp.MustCompile(`\s+`)

func ParseAdminPagination(page, limit int) (int, int, []exception.FieldError) {
	var fields []exception.FieldError
	if page < 1 {
		page = AdminDefaultPage
		fields = append(fields, exception.FieldError{Field: "page", Message: "شماره صفحه باید حداقل ۱ باشد"})
	}
	if page > AdminMaxPage {
		fields = append(fields, exception.FieldError{Field: "page", Message: "شماره صفحه حداکثر ۱۰۰۰۰۰۰ باشد"})
	}
	if limit == 0 {
		limit = AdminDefaultLimit
	}
	if limit < 1 || limit > AdminMaxLimit {
		fields = append(fields, exception.FieldError{Field: "limit", Message: "اندازه صفحه باید بین ۱ تا ۱۰۰ باشد"})
	}
	return page, limit, fields
}

func NormalizeAdminSearch(search string) (string, []exception.FieldError) {
	search = strings.TrimSpace(search)
	search = whitespacePattern.ReplaceAllString(search, " ")
	if len([]rune(search)) > AdminMaxSearchLen {
		return "", []exception.FieldError{{Field: "search", Message: "عبارت جستجو حداکثر ۱۰۰ کاراکتر باشد"}}
	}
	return search, nil
}

func EscapeAdminSearch(search string) string {
	search = strings.ReplaceAll(search, `\`, `\\`)
	search = strings.ReplaceAll(search, `%`, `\%`)
	search = strings.ReplaceAll(search, `_`, `\_`)
	return search
}
