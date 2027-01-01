package provision

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"github.com/shopspring/decimal"

	"nodebytehosting/bytepay-backend/internal/audit"
	"nodebytehosting/bytepay-backend/internal/bridge"
	"nodebytehosting/bytepay-backend/internal/phpstr"
)

const (
	productMorph     = `App\Models\Product`
	configMorph      = `App\Models\ServiceConfig`
	invoiceItemMorph = `App\Models\InvoiceItem`
)

type Pricing interface {
	ServicePrice(ctx context.Context, id int64) (string, error)
}

func (p *Provisioner) WithPricing(pricing Pricing) *Provisioner {
	p.pricing = pricing
	return p
}

type upgradeTx struct {
	p      *Provisioner
	ctx    context.Context
	r      *http.Request
	tx     *sql.Tx
	events []bridge.Event
}

func (u *upgradeTx) audit(e audit.Entry) error {
	return u.p.Audit(u.ctx, u.r, u.tx, e)
}

func (u *upgradeTx) stock(product, quantity int64, sign int64) error {
	var stock sql.NullInt64
	var updated sql.NullString
	if err := u.tx.QueryRowContext(u.ctx, `SELECT stock, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM products WHERE id = ? FOR UPDATE`, product).Scan(&stock, &updated); err != nil {
		return err
	}
	if !stock.Valid || quantity == 0 {
		return nil
	}
	if _, err := u.tx.ExecContext(u.ctx, `UPDATE products SET stock = stock + ?, updated_at = ? WHERE id = ?`, sign*quantity, u.p.Now(), product); err != nil {
		return err
	}
	u.events = append(u.events, bridge.Event{Model: productMorph, ID: product, Event: "updated", Old: map[string]any{"stock": stock.Int64, "updated_at": nullValue(updated)}})
	return nil
}

func nullValue(v sql.NullString) any {
	if v.Valid {
		return v.String
	}
	return nil
}

func (p *Provisioner) CompleteUpgrade(ctx context.Context, r *http.Request, upgradeID int64) error {
	return p.upgrade(ctx, r, upgradeID)
}

func (p *Provisioner) upgrade(ctx context.Context, r *http.Request, upgradeID int64) error {
	var status string
	var serviceID, productID, planID int64
	var upgradeUpdated sql.NullString
	err := p.db.QueryRowContext(ctx, `SELECT status, service_id, product_id, plan_id, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM service_upgrades WHERE id = ?`, upgradeID).
		Scan(&status, &serviceID, &productID, &planID, &upgradeUpdated)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && status != "pending") {
		return nil
	}
	if err != nil {
		return err
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	u := &upgradeTx{p: p, ctx: ctx, r: r, tx: tx}
	now := p.Now()

	if _, err := tx.ExecContext(ctx, `UPDATE service_upgrades SET status = 'completed', updated_at = ? WHERE id = ?`, now, upgradeID); err != nil {
		return err
	}
	if err := u.audit(audit.Entry{Event: "updated", AuditableType: upgradeMorph, AuditableID: upgradeID,
		Old: phpstr.OrderedObject{{Key: "status", Value: "pending"}}, New: phpstr.OrderedObject{{Key: "status", Value: "completed"}}}); err != nil {
		return err
	}
	u.events = append(u.events, bridge.Event{Model: upgradeMorph, ID: upgradeID, Event: "updated", Old: map[string]any{"status": "pending", "updated_at": nullValue(upgradeUpdated)}})

	var oldProduct, oldPlan, quantity int64
	var serviceUpdated sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT product_id, plan_id, quantity, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM services WHERE id = ? FOR UPDATE`, serviceID).
		Scan(&oldProduct, &oldPlan, &quantity, &serviceUpdated); err != nil {
		return err
	}
	if err := u.stock(oldProduct, quantity, 1); err != nil {
		return err
	}
	oldValues, newValues := phpstr.OrderedObject{}, phpstr.OrderedObject{}
	old := map[string]any{}
	if oldProduct != productID {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "product_id", Value: oldProduct})
		newValues = append(newValues, phpstr.KeyValue{Key: "product_id", Value: productID})
		old["product_id"] = oldProduct
	}
	if oldPlan != planID {
		oldValues = append(oldValues, phpstr.KeyValue{Key: "plan_id", Value: oldPlan})
		newValues = append(newValues, phpstr.KeyValue{Key: "plan_id", Value: planID})
		old["plan_id"] = oldPlan
	}
	if len(oldValues) > 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE services SET product_id = ?, plan_id = ?, updated_at = ? WHERE id = ?`, productID, planID, now, serviceID); err != nil {
			return err
		}
		if err := u.audit(audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: serviceID, Old: oldValues, New: newValues}); err != nil {
			return err
		}
		old["updated_at"] = nullValue(serviceUpdated)
		u.events = append(u.events, bridge.Event{Model: serviceMorph, ID: serviceID, Event: "updated", Old: old})
	}
	if err := u.stock(productID, quantity, -1); err != nil {
		return err
	}

	type pair struct{ option, value int64 }
	rows, err := tx.QueryContext(ctx, `SELECT config_option_id, config_value_id FROM service_configs WHERE configurable_type = ? AND configurable_id = ? ORDER BY id`, upgradeMorph, upgradeID)
	if err != nil {
		return err
	}
	var wanted []pair
	for rows.Next() {
		var c pair
		var value sql.NullInt64
		if err := rows.Scan(&c.option, &value); err != nil {
			rows.Close()
			return err
		}
		c.value = value.Int64
		wanted = append(wanted, c)
	}
	rows.Close()
	keep := []any{serviceMorph, serviceID}
	query := `DELETE FROM service_configs WHERE configurable_type = ? AND configurable_id = ?`
	if len(wanted) > 0 {
		query += ` AND config_option_id NOT IN (`
		for i, c := range wanted {
			if i > 0 {
				query += `, `
			}
			query += `?`
			keep = append(keep, c.option)
		}
		query += `)`
	}
	if _, err := tx.ExecContext(ctx, query, keep...); err != nil {
		return err
	}
	for _, c := range wanted {
		var id int64
		var current sql.NullInt64
		var updated sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT id, config_value_id, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM service_configs WHERE configurable_type = ? AND configurable_id = ? AND config_option_id = ? ORDER BY id LIMIT 1`,
			serviceMorph, serviceID, c.option).Scan(&id, &current, &updated)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			res, err := tx.ExecContext(ctx, `INSERT INTO service_configs (config_option_id, config_value_id, configurable_id, configurable_type, updated_at, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
				c.option, c.value, serviceID, serviceMorph, now, now)
			if err != nil {
				return err
			}
			if id, err = res.LastInsertId(); err != nil {
				return err
			}
			if err := u.audit(audit.Entry{Event: "created", AuditableType: configMorph, AuditableID: id, New: phpstr.OrderedObject{
				{Key: "config_option_id", Value: c.option}, {Key: "config_value_id", Value: c.value}, {Key: "configurable_id", Value: serviceID},
				{Key: "configurable_type", Value: serviceMorph}, {Key: "id", Value: id},
			}}); err != nil {
				return err
			}
			u.events = append(u.events, bridge.Event{Model: configMorph, ID: id, Event: "created"})
		case err != nil:
			return err
		case !current.Valid || current.Int64 != c.value:
			if _, err := tx.ExecContext(ctx, `UPDATE service_configs SET config_value_id = ?, updated_at = ? WHERE id = ?`, c.value, now, id); err != nil {
				return err
			}
			var previous any
			if current.Valid {
				previous = current.Int64
			}
			if err := u.audit(audit.Entry{Event: "updated", AuditableType: configMorph, AuditableID: id,
				Old: phpstr.OrderedObject{{Key: "config_value_id", Value: previous}}, New: phpstr.OrderedObject{{Key: "config_value_id", Value: c.value}}}); err != nil {
				return err
			}
			u.events = append(u.events, bridge.Event{Model: configMorph, ID: id, Event: "updated", Old: map[string]any{"config_value_id": previous, "updated_at": nullValue(updated)}})
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.Fire(ctx, r, u.events...)

	if err := p.repriceAfterUpgrade(ctx, r, serviceID); err != nil {
		return err
	}
	var server sql.NullInt64
	if err := p.db.QueryRowContext(ctx, `SELECT e.id FROM products pr LEFT JOIN extensions e ON e.id = pr.server_id AND e.type = 'server' AND e.deleted_at IS NULL WHERE pr.id = ?`, productID).Scan(&server); err != nil {
		return err
	}
	if server.Valid {
		return p.Dispatch(withRequest(ctx, r), "upgradeServer", serviceID, true)
	}
	return nil
}

func (p *Provisioner) repriceAfterUpgrade(ctx context.Context, r *http.Request, serviceID int64) error {
	if p.pricing == nil {
		return errors.New("service pricing is not configured")
	}
	price, err := p.pricing.ServicePrice(ctx, serviceID)
	if err != nil {
		return err
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current string
	var updated sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT price, DATE_FORMAT(updated_at, '%Y-%m-%d %H:%i:%s') FROM services WHERE id = ? FOR UPDATE`, serviceID).Scan(&current, &updated); err != nil {
		return err
	}
	var events []bridge.Event
	now := p.Now()
	if current != price {
		if _, err := tx.ExecContext(ctx, `UPDATE services SET price = ?, updated_at = ? WHERE id = ?`, price, now, serviceID); err != nil {
			return err
		}
		if err := p.Audit(ctx, r, tx, audit.Entry{Event: "updated", AuditableType: serviceMorph, AuditableID: serviceID,
			Old: phpstr.OrderedObject{{Key: "price", Value: current}}, New: phpstr.OrderedObject{{Key: "price", Value: price}}}); err != nil {
			return err
		}
		events = append(events, bridge.Event{Model: serviceMorph, ID: serviceID, Event: "updated", Old: map[string]any{"price": current, "updated_at": nullValue(updated)}})
	}
	var itemID int64
	var itemPrice string
	var itemUpdated sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT ii.id, ii.price, DATE_FORMAT(ii.updated_at, '%Y-%m-%d %H:%i:%s') FROM invoices i
		JOIN invoice_items link ON link.invoice_id = i.id AND link.reference_type = ? AND link.reference_id = ?
		JOIN invoice_items ii ON ii.invoice_id = i.id AND ii.reference_type = ? AND ii.reference_id = ?
		WHERE i.status = 'pending' ORDER BY i.id, ii.id LIMIT 1`, serviceMorph, serviceID, serviceMorph, serviceID).Scan(&itemID, &itemPrice, &itemUpdated)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil {
		a, _ := decimal.NewFromString(itemPrice)
		b, _ := decimal.NewFromString(price)
		if !a.Round(2).Equal(b.Round(2)) {
			if _, err := tx.ExecContext(ctx, `UPDATE invoice_items SET price = ?, updated_at = ? WHERE id = ?`, price, now, itemID); err != nil {
				return err
			}
			if err := p.Audit(ctx, r, tx, audit.Entry{Event: "updated", AuditableType: invoiceItemMorph, AuditableID: itemID,
				Old: phpstr.OrderedObject{{Key: "price", Value: itemPrice}}, New: phpstr.OrderedObject{{Key: "price", Value: price}}}); err != nil {
				return err
			}
			events = append(events, bridge.Event{Model: invoiceItemMorph, ID: itemID, Event: "updated", Old: map[string]any{"price": itemPrice, "updated_at": nullValue(itemUpdated)}})
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	p.Fire(ctx, r, events...)
	return nil
}
