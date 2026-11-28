package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"sukamoto/internal/middleware"
	"sukamoto/internal/pricing"
	"sukamoto/internal/repository"
)

type adminPage struct {
	Title   string
	User    *repository.User
	Stats   map[string]int
	Orders  []adminOrderView
	Pays    []adminPayView
	Error   string
	Success string
}

type adminOrderView struct {
	Code         string
	Customer     string
	Email        string
	Template     string
	Package      string
	AmountLabel  string
	StatusLabel  string
	CreatedLabel string
}

type adminPayView struct {
	ID          int64
	OrderCode   string
	Sender      string
	AmountLabel string
	Method      string
	Date        string
	ProofURL    string
	Customer    string
}

func (h *Handler) Admin(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	stats, err := h.Repo.AdminStats()
	if err != nil {
		log.Printf("admin stats: %v", err)
		http.Error(w, "Gagal memuat statistik", http.StatusInternalServerError)
		return
	}
	orders, err := h.Repo.RecentOrders(15)
	if err != nil {
		log.Printf("admin orders: %v", err)
		http.Error(w, "Gagal memuat pesanan", http.StatusInternalServerError)
		return
	}
	pays, err := h.Repo.PaymentsPending()
	if err != nil {
		log.Printf("admin pays: %v", err)
		http.Error(w, "Gagal memuat pembayaran", http.StatusInternalServerError)
		return
	}

	ov := make([]adminOrderView, 0, len(orders))
	for _, o := range orders {
		ov = append(ov, adminOrderView{
			Code:         o.Code,
			Customer:     o.UserName,
			Email:        o.UserEmail,
			Template:     o.TemplateName,
			Package:      o.PackageName,
			AmountLabel:  pricing.FormatRupiah(o.Amount),
			StatusLabel:  statusLabel(o.Status),
			CreatedLabel: o.CreatedAt.Format("02 Jan 2006 15:04"),
		})
	}
	pv := make([]adminPayView, 0, len(pays))
	for _, p := range pays {
		ord, _ := h.Repo.OrderByID(p.OrderID)
		code, customer := "", ""
		if ord != nil {
			code, customer = ord.Code, ord.UserName
		}
		pv = append(pv, adminPayView{
			ID:          p.ID,
			OrderCode:   code,
			Sender:      p.SenderName,
			AmountLabel: pricing.FormatRupiah(p.Amount),
			Method:      p.PaymentMethod,
			Date:        p.PaymentDate,
			ProofURL:    "/admin/proof/" + p.ProofPath,
			Customer:    customer,
		})
	}

	h.render(w, http.StatusOK, "admin.html", adminPage{
		Title:  "Admin",
		User:   u,
		Stats:  stats,
		Orders: ov,
		Pays:   pv,
	})
}

func (h *Handler) AdminVerifyPayment(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	id, err := strconv.ParseInt(r.PostFormValue("payment_id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "ID tidak valid", http.StatusBadRequest)
		return
	}
	action := r.PostFormValue("action")
	note := strings.TrimSpace(r.PostFormValue("admin_note"))
	approve := action == "approve"

	if err := h.Repo.VerifyPayment(id, u.ID, approve, note); err != nil {
		log.Printf("verify payment: %v", err)
		http.Error(w, "Gagal memverifikasi", http.StatusInternalServerError)
		return
	}

	if approve {
		var orderID int64
		if err := h.Repo.DB.QueryRow(`SELECT order_id FROM payments WHERE id = ?`, id).Scan(&orderID); err == nil {
			if order, err := h.Repo.OrderByID(orderID); err == nil {
				slug, err := h.uniqueSlug(order)
				if err == nil {
					dur, _ := h.Repo.PackageDuration(order.PackageID)
					if dur <= 0 {
						dur = 30
					}
					invID, err := h.Repo.EnsureInvitation(order, slug, dur)
					if err != nil {
						log.Printf("ensure invitation: %v", err)
					} else {
						log.Printf("invitation draft created id=%d slug=%s", invID, slug)
					}
				}
			}
		}
	}
	http.Redirect(w, r, "/admin?ok=verified", http.StatusSeeOther)
}

func (h *Handler) uniqueSlug(order *repository.OrderDetail) (string, error) {
	base := fmt.Sprintf("undangan-%d", order.ID)
	for i := 0; i < 8; i++ {
		slug := base
		if i > 0 {
			b := make([]byte, 2)
			_, _ = rand.Read(b)
			slug = base + "-" + hex.EncodeToString(b)
		}
		exists, err := h.Repo.SlugExists(slug)
		if err != nil {
			return "", err
		}
		if !exists {
			return slug, nil
		}
	}
	return fmt.Sprintf("undangan-%d-%d", order.ID, time.Now().Unix()%10000), nil
}
