package admin

import (
	"net/http"
	"unicode/utf8"

	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/richcontent"
	"nodebytehosting/bytepay-backend/internal/richtext"
	"nodebytehosting/bytepay-backend/internal/validate"
)

func (h *Handlers) ContentPreview(w http.ResponseWriter, r *http.Request) {
	input := laravel.ReadInput(r)
	errs := validate.New(r.Context())
	value, _ := laravel.Field(input, "content")
	content, isString := value.(string)
	switch {
	case value == nil:
	case !isString:
		errs.Add("content", "string", nil)
	case utf8.RuneCountInString(content) > 500000:
		errs.Add("content", "max.string", map[string]string{"max": "500000"})
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	format := "markdown"
	if richtext.IsHTML(content) {
		format = "html"
	}
	laravel.WriteJSON(w, http.StatusOK, map[string]any{"data": map[string]any{"format": format, "html": richcontent.SafeHTML(content)}})
}
