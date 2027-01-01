package admin

import (
	"database/sql"
	"errors"
	"net/http"
	"path/filepath"
	"strings"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/laravel"
	"nodebytehosting/bytepay-backend/internal/phpstr"
	"nodebytehosting/bytepay-backend/internal/reqctx"
	"nodebytehosting/bytepay-backend/internal/validate"
)

var imageMimes = []string{"jpg", "jpeg", "png", "webp", "gif"}

func (h *Handlers) publicRoot() string {
	if h.attachments == "" {
		return ""
	}
	return filepath.Join(h.attachments, "public")
}

type imageTarget struct {
	table, morph, folder, permission, model string
}

var (
	categoryImage = imageTarget{"categories", `App\Models\Category`, "categories", "admin.categories.update", `App\Models\Category`}
	productImage  = imageTarget{"products", `App\Models\Product`, "products", "admin.products.update", `App\Models\Product`}
)

func (h *Handlers) imageRow(w http.ResponseWriter, r *http.Request, t imageTarget, param string) (int64, sql.NullString, sql.NullString, bool) {
	raw := r.PathValue(param)
	var id int64
	var image, updated sql.NullString
	err := h.db.QueryRowContext(r.Context(), "SELECT id, image, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM `"+t.table+"` WHERE id = ?", raw).Scan(&id, &image, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		laravel.WriteError(w, http.StatusNotFound, "No query results for model ["+t.model+"] "+raw, "")
		return 0, image, updated, false
	}
	if err != nil {
		h.fail(w, err)
		return 0, image, updated, false
	}
	return id, image, updated, true
}

func (h *Handlers) setImage(r *http.Request, t imageTarget, id int64, old, next sql.NullString) error {
	if old == next {
		return nil
	}
	ctx := r.Context()
	tx, err := h.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := nowIn(h.location)
	var value any
	if next.Valid {
		value = next.String
	}
	if _, err := tx.ExecContext(ctx, "UPDATE `"+t.table+"` SET image = ?, updated_at = ? WHERE id = ?", value, now, id); err != nil {
		return err
	}
	var before any
	if old.Valid {
		before = old.String
	}
	query, args := audit.Row(r, h.settings.Strings(ctx, "trusted_proxies"), h.location, audit.Entry{Event: "updated", AuditableType: t.morph, AuditableID: id,
		Old: phpstr.OrderedObject{{Key: "image", Value: before}}, New: phpstr.OrderedObject{{Key: "image", Value: value}}})
	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return err
	}
	return tx.Commit()
}

func (h *Handlers) uploadImage(w http.ResponseWriter, r *http.Request, t imageTarget, param string) {
	if !authorize(w, r, t.permission) {
		return
	}
	root := h.publicRoot()
	if root == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	id, previous, _, ok := h.imageRow(w, r, t, param)
	if !ok {
		return
	}
	ctx := r.Context()
	upload, err := laravel.ReadUpload(r, "image")
	if err != nil {
		h.fail(w, err)
		return
	}
	errs := validate.New(ctx)
	switch {
	case !upload.File && upload.Text == nil:
		errs.Add("image", "required", nil)
	case !upload.File:
		errs.Add("image", "file", nil)
		errs.Add("image", "image", nil)
		errs.Add("image", "mimes", map[string]string{"values": strings.Join(imageMimes, ", ")})
	default:
		if !upload.IsImage() {
			errs.Add("image", "image", nil)
		}
		if !upload.MatchesMimes(imageMimes) {
			errs.Add("image", "mimes", map[string]string{"values": strings.Join(imageMimes, ", ")})
		}
		if float64(len(upload.Data))/1024 > 4096 {
			errs.Add("image", "max.file", map[string]string{"max": "4096"})
		}
	}
	if errs.Failed() {
		errs.Write(w)
		return
	}
	path, err := laravel.StorePublic(root, t.folder, upload)
	if err != nil {
		h.fail(w, err)
		return
	}
	if previous.Valid {
		laravel.DeletePublic(root, previous.String)
	}
	if err := h.setImage(r, t, id, previous, sql.NullString{String: path, Valid: true}); err != nil {
		h.fail(w, err)
		return
	}
	writePHP(w, http.StatusOK, phpstr.OrderedObject{{Key: "data", Value: phpstr.OrderedObject{{Key: "image_url", Value: h.appURL + "/storage/" + path}}}})
}

func (h *Handlers) deleteImage(w http.ResponseWriter, r *http.Request, t imageTarget, param string) {
	if !authorize(w, r, t.permission) {
		return
	}
	root := h.publicRoot()
	if root == "" {
		reqctx.ToLaravel(w, r)
		return
	}
	id, previous, _, ok := h.imageRow(w, r, t, param)
	if !ok {
		return
	}
	if previous.Valid {
		laravel.DeletePublic(root, previous.String)
	}
	if err := h.setImage(r, t, id, previous, sql.NullString{}); err != nil {
		h.fail(w, err)
		return
	}
	noContent(w)
}

func (h *Handlers) UploadCategoryImage(w http.ResponseWriter, r *http.Request) {
	h.uploadImage(w, r, categoryImage, "category")
}

func (h *Handlers) DeleteCategoryImage(w http.ResponseWriter, r *http.Request) {
	h.deleteImage(w, r, categoryImage, "category")
}

func (h *Handlers) UploadProductImage(w http.ResponseWriter, r *http.Request) {
	h.uploadImage(w, r, productImage, "product")
}

func (h *Handlers) DeleteProductImage(w http.ResponseWriter, r *http.Request) {
	h.deleteImage(w, r, productImage, "product")
}
