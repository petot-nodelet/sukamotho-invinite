package repository

import (
	"database/sql"
	"errors"
	"time"
)

type OrderDetail struct {
	ID           int64
	Code         string
	UserID       int64
	PackageID    int
	TemplateID   int
	Amount       int64
	Status       string
	TemplateName string
	PackageName  string
	UserName     string
	UserEmail    string
	CreatedAt    time.Time
}

type PaymentRecord struct {
	ID            int64
	OrderID       int64
	SenderName    string
	Amount        int64
	PaymentMethod string
	PaymentDate   string
	ProofPath     string
	Status        string
	AdminNote     string
	VerifiedBy    sql.NullInt64
	VerifiedAt    sql.NullTime
	CreatedAt     time.Time
}

func (r *Repo) OrderByCode(code string) (*OrderDetail, error) {
	row := r.DB.QueryRow(`
		SELECT o.id, o.order_code, o.user_id, o.package_id, o.template_id, o.amount, o.status,
		       t.name, p.name, u.full_name, u.email, o.created_at
		FROM orders o
		JOIN templates t ON t.id = o.template_id
		JOIN packages p ON p.id = o.package_id
		JOIN users u ON u.id = o.user_id
		WHERE o.order_code = ?
	`, code)
	return scanOrderDetail(row)
}

func (r *Repo) OrderByID(id int64) (*OrderDetail, error) {
	row := r.DB.QueryRow(`
		SELECT o.id, o.order_code, o.user_id, o.package_id, o.template_id, o.amount, o.status,
		       t.name, p.name, u.full_name, u.email, o.created_at
		FROM orders o
		JOIN templates t ON t.id = o.template_id
		JOIN packages p ON p.id = o.package_id
		JOIN users u ON u.id = o.user_id
		WHERE o.id = ?
	`, id)
	return scanOrderDetail(row)
}

func scanOrderDetail(row *sql.Row) (*OrderDetail, error) {
	var o OrderDetail
	err := row.Scan(
		&o.ID, &o.Code, &o.UserID, &o.PackageID, &o.TemplateID, &o.Amount, &o.Status,
		&o.TemplateName, &o.PackageName, &o.UserName, &o.UserEmail, &o.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *Repo) UpdateOrderStatus(orderID int64, status string) error {
	_, err := r.DB.Exec(`UPDATE orders SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, status, orderID)
	return err
}

func (r *Repo) CreatePayment(orderID int64, senderName string, amount int64, method, paymentDate, proofPath string) (int64, error) {
	res, err := r.DB.Exec(`
		INSERT INTO payments (order_id, sender_name, amount, payment_method, payment_date, proof_path, status)
		VALUES (?, ?, ?, ?, ?, ?, 'payment_submitted')
	`, orderID, senderName, amount, method, paymentDate, proofPath)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *Repo) LatestPaymentByOrder(orderID int64) (*PaymentRecord, error) {
	row := r.DB.QueryRow(`
		SELECT id, order_id, sender_name, amount, payment_method, payment_date, proof_path,
		       status, COALESCE(admin_note,''), verified_by, verified_at, created_at
		FROM payments WHERE order_id = ? ORDER BY id DESC LIMIT 1
	`, orderID)
	var p PaymentRecord
	err := row.Scan(
		&p.ID, &p.OrderID, &p.SenderName, &p.Amount, &p.PaymentMethod, &p.PaymentDate, &p.ProofPath,
		&p.Status, &p.AdminNote, &p.VerifiedBy, &p.VerifiedAt, &p.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *Repo) PaymentsPending() ([]PaymentRecord, error) {
	rows, err := r.DB.Query(`
		SELECT id, order_id, sender_name, amount, payment_method, payment_date, proof_path,
		       status, COALESCE(admin_note,''), verified_by, verified_at, created_at
		FROM payments WHERE status = 'payment_submitted' ORDER BY id ASC LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []PaymentRecord
	for rows.Next() {
		var p PaymentRecord
		if err := rows.Scan(
			&p.ID, &p.OrderID, &p.SenderName, &p.Amount, &p.PaymentMethod, &p.PaymentDate, &p.ProofPath,
			&p.Status, &p.AdminNote, &p.VerifiedBy, &p.VerifiedAt, &p.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (r *Repo) VerifyPayment(paymentID, adminID int64, approve bool, note string) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var orderID int64
	var orderStatus string
	err = tx.QueryRow(`SELECT order_id FROM payments WHERE id = ?`, paymentID).Scan(&orderID)
	if err != nil {
		return err
	}
	err = tx.QueryRow(`SELECT status FROM orders WHERE id = ?`, orderID).Scan(&orderStatus)
	if err != nil {
		return err
	}

	status := "payment_rejected"
	orderNew := "pending_payment"
	if approve {
		status = "payment_verified"
		orderNew = "paid"
	}

	_, err = tx.Exec(`
		UPDATE payments SET status = ?, admin_note = ?, verified_by = ?, verified_at = CURRENT_TIMESTAMP
		WHERE id = ?
	`, status, note, adminID, paymentID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE orders SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, orderNew, orderID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (r *Repo) AdminStats() (map[string]int, error) {
	stats := map[string]int{}
	queries := map[string]string{
		"customers":        `SELECT COUNT(1) FROM users WHERE role = 'customer'`,
		"orders":           `SELECT COUNT(1) FROM orders`,
		"pending_payments": `SELECT COUNT(1) FROM payments WHERE status = 'payment_submitted'`,
		"paid_orders":      `SELECT COUNT(1) FROM orders WHERE status = 'paid'`,
		"active_invites":   `SELECT COUNT(1) FROM invitations WHERE status = 'active'`,
		"expired_invites":  `SELECT COUNT(1) FROM invitations WHERE status = 'expired'`,
	}
	for k, q := range queries {
		var n int
		if err := r.DB.QueryRow(q).Scan(&n); err != nil {
			return nil, err
		}
		stats[k] = n
	}
	return stats, nil
}

func (r *Repo) RecentOrders(limit int) ([]OrderDetail, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := r.DB.Query(`
		SELECT o.id, o.order_code, o.user_id, o.package_id, o.template_id, o.amount, o.status,
		       t.name, p.name, u.full_name, u.email, o.created_at
		FROM orders o
		JOIN templates t ON t.id = o.template_id
		JOIN packages p ON p.id = o.package_id
		JOIN users u ON u.id = o.user_id
		ORDER BY o.id DESC LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []OrderDetail
	for rows.Next() {
		var o OrderDetail
		if err := rows.Scan(
			&o.ID, &o.Code, &o.UserID, &o.PackageID, &o.TemplateID, &o.Amount, &o.Status,
			&o.TemplateName, &o.PackageName, &o.UserName, &o.UserEmail, &o.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, o)
	}
	return list, rows.Err()
}

// EnsureInvitation creates a draft invitation for a paid order if none exists.
func (r *Repo) EnsureInvitation(order *OrderDetail, slug string, durationDays int) (int64, error) {
	var existing int64
	err := r.DB.QueryRow(`SELECT id FROM invitations WHERE order_id = ?`, order.ID).Scan(&existing)
	if err == nil {
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	expires := time.Now().AddDate(0, 0, durationDays)
	res, err := r.DB.Exec(`
		INSERT INTO invitations (user_id, order_id, package_id, template_id, slug, status, expires_at)
		VALUES (?, ?, ?, ?, ?, 'draft', ?)
	`, order.UserID, order.ID, order.PackageID, order.TemplateID, slug, expires)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
