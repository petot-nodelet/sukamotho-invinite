package handlers

import (
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"sukamoto/internal/middleware"
	"sukamoto/internal/pricing"
	"sukamoto/internal/repository"
	"sukamoto/internal/services"
)

type paymentPage struct {
	Title       string
	Error       string
	Success     string
	Order       *repository.OrderDetail
	AmountLabel string
	Payment     *repository.PaymentRecord
	User        *repository.User
	BankInfo    string
	QRISHint    string
}

func (h *Handler) PaymentPage(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	code := strings.TrimSpace(r.URL.Query().Get("order"))
	if code == "" {
		http.Error(w, "Kode pesanan wajib", http.StatusBadRequest)
		return
	}
	order, err := h.Repo.OrderByCode(code)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if order.UserID != u.ID && u.Role != "admin" {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	var pay *repository.PaymentRecord
	if p, err := h.Repo.LatestPaymentByOrder(order.ID); err == nil {
		pay = p
	}
	h.render(w, http.StatusOK, "payment.html", paymentPage{
		Title:       "Pembayaran",
		Order:       order,
		AmountLabel: pricing.FormatRupiah(order.Amount),
		Payment:     pay,
		User:        u,
		BankInfo:    "Transfer ke rekening resmi SUKAMOTO (dikelola admin). Setelah transfer, unggah bukti di bawah.",
		QRISHint:    "Atau scan QRIS resmi yang disediakan admin.",
	})
}

func (h *Handler) PaymentSubmit(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	r.Body = http.MaxBytesReader(w, r.Body, h.MaxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(h.MaxUploadBytes + 1<<20); err != nil {
		http.Error(w, "Ukuran form terlalu besar", http.StatusRequestEntityTooLarge)
		return
	}
	code := strings.TrimSpace(r.FormValue("order_code"))
	sender := strings.TrimSpace(r.FormValue("sender_name"))
	method := strings.TrimSpace(r.FormValue("payment_method"))
	payDate := strings.TrimSpace(r.FormValue("payment_date"))
	if payDate == "" {
		payDate = time.Now().Format("2006-01-02")
	}
	if sender == "" || len(sender) > 100 {
		h.paymentError(w, r, code, "Nama pengirim wajib diisi.")
		return
	}
	if method != "qris" && method != "bank_transfer" {
		h.paymentError(w, r, code, "Metode pembayaran tidak valid.")
		return
	}

	order, err := h.Repo.OrderByCode(code)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if order.UserID != u.ID {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	if order.Status != "pending_payment" && order.Status != "payment_submitted" {
		h.paymentError(w, r, code, "Pesanan ini tidak dapat menerima pembayaran baru.")
		return
	}

	file, hdr, err := r.FormFile("proof")
	if err != nil {
		h.paymentError(w, r, code, "Bukti pembayaran wajib diunggah.")
		return
	}
	defer file.Close()

	uploadDir := h.UploadDir
	if uploadDir == "" {
		uploadDir = "./data/uploads"
	}
	rel, err := services.SaveUpload(file, hdr, uploadDir, "payments", h.MaxUploadBytes)
	if errors.Is(err, services.ErrUploadType) {
		h.paymentError(w, r, code, "Format file harus JPG, PNG, atau WEBP.")
		return
	}
	if errors.Is(err, services.ErrUploadTooLarge) {
		h.paymentError(w, r, code, "Ukuran file melebihi batas.")
		return
	}
	if err != nil {
		log.Printf("upload proof: %v", err)
		h.paymentError(w, r, code, "Gagal menyimpan bukti pembayaran.")
		return
	}

	if _, err := h.Repo.CreatePayment(order.ID, sender, order.Amount, method, payDate, rel); err != nil {
		log.Printf("create payment: %v", err)
		h.paymentError(w, r, code, "Gagal mencatat pembayaran.")
		return
	}
	if err := h.Repo.UpdateOrderStatus(order.ID, "payment_submitted"); err != nil {
		log.Printf("update order: %v", err)
	}
	http.Redirect(w, r, "/payment?order="+code+"&ok=1", http.StatusSeeOther)
}

func (h *Handler) paymentError(w http.ResponseWriter, r *http.Request, code, msg string) {
	order, _ := h.Repo.OrderByCode(code)
	u := middleware.UserFrom(r)
	page := paymentPage{Title: "Pembayaran", Error: msg, User: u}
	if order != nil {
		page.Order = order
		page.AmountLabel = pricing.FormatRupiah(order.Amount)
	}
	h.render(w, http.StatusBadRequest, "payment.html", page)
}

func (h *Handler) ServeProof(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFrom(r)
	if u == nil || u.Role != "admin" {
		http.Error(w, "403 Forbidden", http.StatusForbidden)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/admin/proof/")
	path = filepath.Clean(path)
	if path == "." || strings.Contains(path, "..") {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(h.UploadDir, path)
	http.ServeFile(w, r, full)
}

// ServeMedia serves gallery (and similar) uploads publicly by relative path under upload dir.
// Only files under gallery/ are exposed publicly; payment proofs remain admin-only.
func (h *Handler) ServeMedia(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/media/")
	path = filepath.Clean(path)
	if path == "." || strings.Contains(path, "..") || !strings.HasPrefix(path, "gallery/") {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(h.UploadDir, path)
	http.ServeFile(w, r, full)
}
