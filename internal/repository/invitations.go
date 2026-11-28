package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

type Invitation struct {
	ID           int64
	UserID       int64
	OrderID      int64
	PackageID    int
	TemplateID   int
	Slug         string
	Status       string
	ExpiresAt    sql.NullTime
	CreatedAt    time.Time
	UpdatedAt    time.Time
	TemplateName string
	TemplateCode string
	GroomName    string
	BrideName    string
	CoverPath    string
}

type InvitationEvent struct {
	ID          int64
	EventName   string
	EventDate   string
	StartTime   string
	EndTime     string
	Timezone    string
	VenueName   string
	Address     string
	MapsURL     string
	Description string
	SortOrder   int
}

type InvitationPhoto struct {
	ID        int64
	Category  string
	FilePath  string
	Caption   string
	SortOrder int
}

type ModuleData map[string]any

func (r *Repo) InvitationByID(id int64) (*Invitation, error) {
	row := r.DB.QueryRow(`
		SELECT i.id, i.user_id, i.order_id, i.package_id, i.template_id, i.slug, i.status,
		       i.expires_at, i.created_at, i.updated_at,
		       t.name, t.code
		FROM invitations i
		JOIN templates t ON t.id = i.template_id
		WHERE i.id = ?
	`, id)
	return scanInvitation(row)
}

func (r *Repo) InvitationBySlug(slug string) (*Invitation, error) {
	row := r.DB.QueryRow(`
		SELECT i.id, i.user_id, i.order_id, i.package_id, i.template_id, i.slug, i.status,
		       i.expires_at, i.created_at, i.updated_at,
		       t.name, t.code
		FROM invitations i
		JOIN templates t ON t.id = i.template_id
		WHERE i.slug = ?
	`, slug)
	inv, err := scanInvitation(row)
	if err != nil {
		return nil, err
	}
	_ = r.hydrateCoupleNames(inv)
	return inv, nil
}

func (r *Repo) InvitationByUser(userID int64) ([]Invitation, error) {
	rows, err := r.DB.Query(`
		SELECT i.id, i.user_id, i.order_id, i.package_id, i.template_id, i.slug, i.status,
		       i.expires_at, i.created_at, i.updated_at,
		       t.name, t.code
		FROM invitations i
		JOIN templates t ON t.id = i.template_id
		WHERE i.user_id = ?
		ORDER BY i.id DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Invitation
	for rows.Next() {
		inv, err := scanInvitationRows(rows)
		if err != nil {
			return nil, err
		}
		_ = r.hydrateCoupleNames(&inv)
		list = append(list, inv)
	}
	return list, rows.Err()
}

func scanInvitation(row *sql.Row) (*Invitation, error) {
	var inv Invitation
	err := row.Scan(
		&inv.ID, &inv.UserID, &inv.OrderID, &inv.PackageID, &inv.TemplateID, &inv.Slug, &inv.Status,
		&inv.ExpiresAt, &inv.CreatedAt, &inv.UpdatedAt,
		&inv.TemplateName, &inv.TemplateCode,
	)
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

func scanInvitationRows(rows *sql.Rows) (Invitation, error) {
	var inv Invitation
	err := rows.Scan(
		&inv.ID, &inv.UserID, &inv.OrderID, &inv.PackageID, &inv.TemplateID, &inv.Slug, &inv.Status,
		&inv.ExpiresAt, &inv.CreatedAt, &inv.UpdatedAt,
		&inv.TemplateName, &inv.TemplateCode,
	)
	return inv, err
}

func (r *Repo) hydrateCoupleNames(inv *Invitation) error {
	raw, err := r.ModuleJSON(inv.ID, "basic_info")
	if err != nil {
		return err
	}
	if raw == "" || raw == "{}" {
		return nil
	}
	var data map[string]string
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return err
	}
	inv.GroomName = data["groom_name"]
	inv.BrideName = data["bride_name"]
	return nil
}

func (r *Repo) UpdateInvitationStatus(id int64, status string) error {
	_, err := r.DB.Exec(`UPDATE invitations SET status = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, status, id)
	return err
}

func (r *Repo) ActivateInvitation(id int64) error {
	return r.UpdateInvitationStatus(id, "active")
}

func (r *Repo) ModuleJSON(invitationID int64, key string) (string, error) {
	var data string
	err := r.DB.QueryRow(`
		SELECT data_json FROM invitation_modules WHERE invitation_id = ? AND module_key = ?
	`, invitationID, key).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return "{}", nil
	}
	return data, err
}

func (r *Repo) UpsertModule(invitationID int64, key string, dataJSON string, completed bool) error {
	done := 0
	if completed {
		done = 1
	}
	_, err := r.DB.Exec(`
		INSERT INTO invitation_modules (invitation_id, module_key, data_json, is_completed, updated_at)
		VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(invitation_id, module_key) DO UPDATE SET
			data_json = excluded.data_json,
			is_completed = excluded.is_completed,
			updated_at = CURRENT_TIMESTAMP
	`, invitationID, key, dataJSON, done)
	return err
}

func (r *Repo) ReplaceEvents(invitationID int64, events []InvitationEvent) error {
	tx, err := r.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM invitation_events WHERE invitation_id = ?`, invitationID); err != nil {
		return err
	}
	for i, e := range events {
		_, err := tx.Exec(`
			INSERT INTO invitation_events
			(invitation_id, event_name, event_date, start_time, end_time, timezone, venue_name, address, maps_url, description, sort_order)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, invitationID, e.EventName, e.EventDate, e.StartTime, e.EndTime, e.Timezone, e.VenueName, e.Address, e.MapsURL, e.Description, i)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *Repo) EventsByInvitation(invitationID int64) ([]InvitationEvent, error) {
	rows, err := r.DB.Query(`
		SELECT id, event_name, event_date, start_time, COALESCE(end_time,''), timezone,
		       venue_name, address, COALESCE(maps_url,''), COALESCE(description,''), sort_order
		FROM invitation_events WHERE invitation_id = ? ORDER BY sort_order, id
	`, invitationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []InvitationEvent
	for rows.Next() {
		var e InvitationEvent
		if err := rows.Scan(&e.ID, &e.EventName, &e.EventDate, &e.StartTime, &e.EndTime, &e.Timezone,
			&e.VenueName, &e.Address, &e.MapsURL, &e.Description, &e.SortOrder); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

func (r *Repo) PhotosByInvitation(invitationID int64) ([]InvitationPhoto, error) {
	rows, err := r.DB.Query(`
		SELECT id, category, file_path, COALESCE(caption,''), sort_order
		FROM invitation_photos WHERE invitation_id = ? ORDER BY sort_order, id
	`, invitationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []InvitationPhoto
	for rows.Next() {
		var p InvitationPhoto
		if err := rows.Scan(&p.ID, &p.Category, &p.FilePath, &p.Caption, &p.SortOrder); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

func (r *Repo) AddPhoto(invitationID int64, category, path, caption string, sort int) error {
	_, err := r.DB.Exec(`
		INSERT INTO invitation_photos (invitation_id, category, file_path, caption, sort_order)
		VALUES (?, ?, ?, ?, ?)
	`, invitationID, category, path, caption, sort)
	return err
}

func (r *Repo) CountPhotos(invitationID int64) (int, error) {
	var n int
	err := r.DB.QueryRow(`SELECT COUNT(1) FROM invitation_photos WHERE invitation_id = ? AND category = 'gallery'`, invitationID).Scan(&n)
	return n, err
}

func (r *Repo) SlugExists(slug string) (bool, error) {
	var n int
	err := r.DB.QueryRow(`SELECT COUNT(1) FROM invitations WHERE slug = ?`, slug).Scan(&n)
	return n > 0, err
}

func (r *Repo) PackageDuration(packageID int) (int, error) {
	var d int
	err := r.DB.QueryRow(`SELECT duration_days FROM packages WHERE id = ?`, packageID).Scan(&d)
	return d, err
}
